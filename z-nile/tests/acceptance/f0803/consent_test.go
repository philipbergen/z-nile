package model_test

// f0803 (sequestered): black-box acceptance tests for consented one-step-down model
// substitutes, human-terminal guards, publish/trackerstate vetting, gating, substitution
// recording, and approval: both. Standard library only; check.sh overlays this file into
// internal/cmd/model (`go test -overlay`).

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/trackerfmt"
	"znile/internal/trackerstate"
)

const f0803ModelsTOML = `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }

[clis.grok]
xlight = { model = "grok-4.7" }
light = { model = "grok-4.7", effort = "high" }

[clis.agy]
xlight = { model = "gemini-helium-low" }
light = { model = "gemini-helium-medium" }
heavy = { model = "gemini-helium-high" }

[clis.agy.review]
light = { model = "gemini-4-neon-low" }
heavy = { model = "gemini-4-neon-medium" }

[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "gemini-helium" }
heavy = { model = "gemini-4-neon" }
ultra = { model = "gemini-4-carbon" }
max_calls = 200
max_minutes = 240

[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }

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

func f0803SetupRepo(t *testing.T, extra map[string]string) (repo, origin string) {
	t.Helper()
	base := t.TempDir()
	origin = filepath.Join(base, "origin.git")
	repo = filepath.Join(base, "repo")
	run := func(dir, name string, args ...string) string {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(f0803CleanEnv(),
			"GIT_AUTHOR_NAME=Tester",
			"GIT_AUTHOR_EMAIL=tester@example.invalid",
			"GIT_COMMITTER_NAME=Tester",
			"GIT_COMMITTER_EMAIL=tester@example.invalid",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v failed: %v\n%s", name, args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	run(base, "git", "init", "-q", "--bare", origin)
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/lib/fence.sh":  "pickman_guarded() { echo unguarded; return 0; }\n",
		".trackers/next":       "issue 20 a-b-c\nraft 2 d-e-f\n",
		".models.toml":         f0803ModelsTOML,
	}
	for k, v := range extra {
		files[k] = v
	}
	for rel, content := range files {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run(repo, "git", "init", "-q", "-b", "main")
	run(repo, "git", "config", "user.name", "Tester")
	run(repo, "git", "config", "user.email", "tester@example.invalid")
	run(repo, "git", "remote", "add", "origin", origin)
	run(repo, "git", "add", "-A")
	run(repo, "git", "commit", "-q", "-m", "seed")
	run(origin, "git", "fetch", "-q", repo, "HEAD:refs/heads/main")
	run(repo, "git", "update-ref", "refs/remotes/origin/main", "HEAD")
	return repo, origin
}

func f0803CleanEnv() []string {
	drop := map[string]bool{
		"ZN_CLI":                      true,
		"ZN_DISPATCH":                 true,
		"ZN_DISPATCH_DIR":             true,
		"ZN_DISPATCH_HOME":            true,
		"ZN_DISPATCH_CLI":             true,
		"ZN_DISPATCHER_PID":           true,
		"ZN_PUBLISH_BROKER":           true,
		"ZN_PUBLISH_TOKEN":            true,
		"ZN_STAGE_DIR":                true,
		"ZN_STAGE_ROOT":               true,
		"ZN_ACTOR":                    true,
		"ZN_HEADLESS":                 true,
		"ZN_APPROVE_SESSION":          true,
		"CLAUDECODE":                  true,
		"AI_AGENT":                    true,
		"CLAUDE_CODE_SESSION_ID":      true,
		"CURSOR_AGENT":                true,
		"GROK_SESSION_ID":             true,
		"KIMI_SESSION_ID":             true,
		"KIMI_CODE_SESSION_ID":        true,
		"ANTIGRAVITY_AGENT":           true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"HOME":                        true,
		"GIT_CONFIG_GLOBAL":           true,
		"GIT_CONFIG_NOSYSTEM":         true,
		"GIT_AUTHOR_NAME":             true,
		"GIT_COMMITTER_NAME":          true,
		"ZN_WORKER":                   true,
		"ZN_WORKER_PID":               true,
		"ZN_LIVE_BIN":                 true,
		"ZN_ACCOUNT":                  true,
	}
	out := make([]string, 0)
	for _, kv := range os.Environ() {
		if k, _, ok := strings.Cut(kv, "="); ok && !drop[k] {
			out = append(out, kv)
		}
	}
	return append(out, "ZN_LIVE=off")
}

func f0803GitShow(t *testing.T, repo, spec string) (string, bool) {
	t.Helper()
	cmd := exec.Command("git", "-C", repo, "show", spec)
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}

func f0803GitOut(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func f0803GitCommitFile(t *testing.T, repo, parent, subject, path, mode, content string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", repo, "hash-object", "-w", "--stdin")
	cmd.Stdin = strings.NewReader(content)
	blobOut, err := cmd.Output()
	if err != nil {
		t.Fatalf("hash-object: %v", err)
	}
	blob := strings.TrimSpace(string(blobOut))
	idx := filepath.Join(t.TempDir(), "index")
	run := func(args ...string) string {
		c := exec.Command("git", append([]string{"-C", repo}, args...)...)
		c.Env = append(f0803CleanEnv(), "GIT_INDEX_FILE="+idx, "GIT_AUTHOR_NAME=Tester", "GIT_AUTHOR_EMAIL=tester@example.invalid", "GIT_COMMITTER_NAME=Tester", "GIT_COMMITTER_EMAIL=tester@example.invalid")
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatalf("git %v: %v\n%s", args, e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	run("read-tree", parent)
	run("update-index", "--add", "--cacheinfo", mode+","+blob+","+path)
	tree := run("write-tree")
	return run("commit-tree", tree, "-p", parent, "-m", subject)
}

func f0803GitCommitMulti(t *testing.T, repo, parent, subject string, files map[string]string) string {
	t.Helper()
	idx := filepath.Join(t.TempDir(), "index")
	run := func(args ...string) string {
		c := exec.Command("git", append([]string{"-C", repo}, args...)...)
		c.Env = append(f0803CleanEnv(), "GIT_INDEX_FILE="+idx, "GIT_AUTHOR_NAME=Tester", "GIT_AUTHOR_EMAIL=tester@example.invalid", "GIT_COMMITTER_NAME=Tester", "GIT_COMMITTER_EMAIL=tester@example.invalid")
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatalf("git %v: %v\n%s", args, e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	run("read-tree", parent)
	for path, content := range files {
		hc := exec.Command("git", "-C", repo, "hash-object", "-w", "--stdin")
		hc.Stdin = strings.NewReader(content)
		b, err := hc.Output()
		if err != nil {
			t.Fatalf("hash-object: %v", err)
		}
		run("update-index", "--add", "--cacheinfo", "100644,"+strings.TrimSpace(string(b))+","+path)
	}
	tree := run("write-tree")
	return run("commit-tree", tree, "-p", parent, "-m", subject)
}

func f0803ExecZN(t *testing.T, repo string, env []string, args ...string) (int, string, string) {
	t.Helper()
	bin := os.Getenv("ZN_F0803_BIN")
	if bin == "" {
		t.Fatal("ZN_F0803_BIN is not set (run via check.sh)")
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = repo
	cmd.Env = env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return code, out.String(), errBuf.String()
}

func TestF0803AC1_ConsentCommandAndGuards(t *testing.T) {
	t.Parallel()
	repo, _ := f0803SetupRepo(t, nil)

	// Human-terminal guards refuse ZN_DISPATCH, ZN_APPROVE_SESSION, agent markers, and non-TTY stdin.
	for _, tc := range []struct {
		name string
		env  []string
		tty  bool
	}{
		{"dispatch", append(f0803CleanEnv(), "ZN_DISPATCH=1"), true},
		{"approve_session", append(f0803CleanEnv(), "ZN_APPROVE_SESSION=run1"), true},
		{"agent_marker", append(f0803CleanEnv(), "CLAUDECODE=1"), true},
		{"non_tty", f0803CleanEnv(), false},
	} {
		var out, errBuf bytes.Buffer
		code := model.Run(context.Background(), nil, map[string][]string{"--consent": {"grok"}}, query.Options{
			Dir:          repo,
			Env:          tc.env,
			Stdout:       &out,
			Stderr:       &errBuf,
			StdinIsTTY:   func() bool { return tc.tty },
			ReadTerminal: func() string { return "y" },
		})
		if code == 0 {
			t.Fatalf("expected refusal for %s, got exit 0 stdout=%q", tc.name, out.String())
		}
	}

	// Empty git config user.name is refused before prompting or writing.
	emptyUserRepo, _ := f0803SetupRepo(t, nil)
	f0803GitOut(t, emptyUserRepo, "config", "--unset", "user.name")
	emptyUserEnv := append(f0803CleanEnv(), "HOME="+t.TempDir(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	var euOut, euErr bytes.Buffer
	euCode := model.Run(context.Background(), nil, map[string][]string{"--consent": {"grok"}}, query.Options{
		Dir:          emptyUserRepo,
		Env:          emptyUserEnv,
		Stdout:       &euOut,
		Stderr:       &euErr,
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { t.Fatal("must not prompt when user.name is empty"); return "y" },
	})
	if euCode == 0 {
		t.Fatalf("expected refusal for empty user.name, got exit 0 stdout=%q", euOut.String())
	}

	// Deterministic gap ordering (writing then review, xlight..ultra):
	// Answer "y" to writing/heavy and "n" to review/heavy; ultra (multi-tier jump) and xlight are ineligible.
	answers := []string{"y", "n"}
	idx := 0
	var out, errBuf bytes.Buffer
	code := model.Run(context.Background(), nil, map[string][]string{"--consent": {"grok"}}, query.Options{
		Dir:        repo,
		Env:        f0803CleanEnv(),
		Stdout:     &out,
		Stderr:     &errBuf,
		StdinIsTTY: func() bool { return true },
		ReadTerminal: func() string {
			if idx >= len(answers) {
				t.Fatalf("unexpected extra prompt #%d", idx+1)
			}
			a := answers[idx]
			idx++
			return a
		},
	})
	if code != 0 {
		t.Fatalf("consent grok y/n failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	consentText, ok := f0803GitShow(t, repo, "origin/main:"+guardutil.ConsentFile)
	if !ok {
		t.Fatalf("missing %s on origin/main after consent", guardutil.ConsentFile)
	}
	rows, err := guardutil.ParseConsent(consentText, guardutil.ConsentFile)
	if err != nil {
		t.Fatalf("ParseConsent: %v\n%s", err, consentText)
	}
	if len(rows) != 2 {
		t.Fatalf("want exactly 2 consent rows (writing/heavy=yes, review/heavy=no), got %d: %+v", len(rows), rows)
	}
	if rows[0].CLI != "grok" || rows[0].Kind != "writing" || rows[0].Needed != "heavy" || !slices.Equal(rows[0].StandIn, []string{"grok-4.7-high"}) || rows[0].Answer != "yes" {
		t.Fatalf("row 0 mismatch: %+v", rows[0])
	}
	if rows[1].CLI != "grok" || rows[1].Kind != "review" || rows[1].Needed != "heavy" || !slices.Equal(rows[1].StandIn, []string{"grok-4.7-high"}) || rows[1].Answer != "no" {
		t.Fatalf("row 1 mismatch: %+v", rows[1])
	}

	// publish.Allowed root check and ValidateChanges fail-closed / invariant checks.
	if !publish.Allowed(guardutil.ConsentFile, []string{".trackers/z-nile"}, ".trackers/next") {
		t.Fatalf("publish.Allowed rejected %s with .trackers/z-nile root", guardutil.ConsentFile)
	}
	if publish.Allowed(guardutil.ConsentFile, []string{".trackers/pickman"}, ".trackers/next") {
		t.Fatalf("publish.Allowed accepted %s without .trackers/z-nile root", guardutil.ConsentFile)
	}
	goodAppend := consentText + "2026-12-27T10:00:00Z\tTester\tagy\treview\tultra\tgemini-4-neon-medium\tyes\n"
	readExisting := func(p string) (string, bool, error) {
		if p == guardutil.ConsentFile {
			return consentText, true, nil
		}
		return "", false, nil
	}
	if err := publish.ValidateChanges([]publish.Change{{Path: guardutil.ConsentFile, Content: goodAppend, Mode: "100644"}}, map[string]string{}, readExisting, []string{".trackers/z-nile"}, ".trackers/next", publish.GuardOptions{}); err == nil {
		t.Fatalf("ValidateChanges must fail closed when ValidateConsent is nil")
	}
	gOpts := publish.GuardOptions{
		ValidateConsent: func(path, existing string, hasExisting bool, content string) error {
			return guardutil.ValidateConsentEdit(existing, hasExisting, content, path, "")
		},
	}
	if err := publish.ValidateChanges([]publish.Change{{Path: guardutil.ConsentFile, Content: goodAppend, Mode: "100755"}}, map[string]string{}, readExisting, []string{".trackers/z-nile"}, ".trackers/next", gOpts); err == nil {
		t.Fatalf("ValidateChanges must reject mode 100755")
	}
	if err := publish.ValidateChanges([]publish.Change{{Path: guardutil.ConsentFile, Content: strings.ReplaceAll(goodAppend, "\n", "\r\n"), Mode: "100644"}}, map[string]string{}, readExisting, []string{".trackers/z-nile"}, ".trackers/next", gOpts); err == nil {
		t.Fatalf("ValidateChanges must reject CR")
	}
	mutatedPrefix := strings.Replace(goodAppend, "\tyes\n", "\tno\n", 1)
	if err := publish.ValidateChanges([]publish.Change{{Path: guardutil.ConsentFile, Content: mutatedPrefix, Mode: "100644"}}, map[string]string{}, readExisting, []string{".trackers/z-nile"}, ".trackers/next", gOpts); err == nil {
		t.Fatalf("ValidateChanges must reject prefix mutation")
	}
	if err := publish.ValidateChanges([]publish.Change{{Path: guardutil.ConsentFile, Content: goodAppend, Mode: "100644"}}, map[string]string{}, readExisting, []string{".trackers/z-nile"}, ".trackers/next", gOpts); err != nil {
		t.Fatalf("ValidateChanges rejected valid append: %v", err)
	}

	// trackerstate.IsConfig and VetModelConsentCommit positive + negative cases.
	if !trackerstate.IsConfig(guardutil.ConsentFile) {
		t.Fatalf("trackerstate.IsConfig(%s) = false, want true", guardutil.ConsentFile)
	}
	regAt := func(string) (projects.Registry, bool) {
		return projects.Registry{Projects: []projects.Project{{Name: "z-nile", Root: ".trackers/z-nile"}}}, true
	}
	gitFn := func(args ...string) (string, bool) {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		b, err := cmd.Output()
		if err != nil {
			return "", false
		}
		return strings.TrimSpace(string(b)), true
	}
	head := f0803GitOut(t, repo, "rev-parse", "origin/main")
	if ok, why := trackerstate.VetModelConsentCommit(gitFn, head, regAt); !ok {
		t.Fatalf("VetModelConsentCommit rejected valid consent commit: %s", why)
	}
	for _, neg := range []struct {
		name string
		sha  string
	}{
		{"bad_subject", f0803GitCommitFile(t, repo, head, "tracker: bad subject", guardutil.ConsentFile, "100644", consentText+"2026-12-27T10:00:00Z\tTester\tgrok\treview\theavy\tgrok-4.7-high\tyes\n")},
		{"cli_mismatch", f0803GitCommitFile(t, repo, head, "tracker: model-consent grok", guardutil.ConsentFile, "100644", goodAppend)},
		{"mode_100755", f0803GitCommitFile(t, repo, head, "tracker: model-consent grok", guardutil.ConsentFile, "100755", consentText+"2026-12-27T10:00:00Z\tTester\tgrok\treview\theavy\tgrok-4.7-high\tyes\n")},
		{"cr_content", f0803GitCommitFile(t, repo, head, "tracker: model-consent grok", guardutil.ConsentFile, "100644", strings.ReplaceAll(consentText, "\n", "\r\n")+"2026-12-27T10:00:00Z\tTester\tgrok\treview\theavy\tgrok-4.7-high\tyes\n")},
		{"deleted_row", f0803GitCommitFile(t, repo, head, "tracker: model-consent grok", guardutil.ConsentFile, "100644", "# model consent\nwhen\twho\tcli\tkind\tneeded\tstand-in\tanswer\n")},
		{"no_append", f0803GitCommitFile(t, repo, head, "tracker: model-consent grok", guardutil.ConsentFile, "100644", consentText)},
		{"multi_file", f0803GitCommitMulti(t, repo, head, "tracker: model-consent grok", map[string]string{guardutil.ConsentFile: consentText + "2026-12-27T10:00:00Z\tTester\tgrok\treview\theavy\tgrok-4.7-high\tyes\n", "extra.txt": "x\n"})},
	} {
		if ok, _ := trackerstate.VetModelConsentCommit(gitFn, neg.sha, regAt); ok {
			t.Fatalf("VetModelConsentCommit unexpectedly accepted %s", neg.name)
		}
	}
	emptyAdd := f0803GitCommitFile(t, repo, f0803GitOut(t, repo, "rev-parse", head+"^1"), "tracker: model-consent grok", guardutil.ConsentFile, "100644", "# model consent\nwhen\twho\tcli\tkind\tneeded\tstand-in\tanswer\n")
	if ok, _ := trackerstate.VetModelConsentCommit(gitFn, emptyAdd, regAt); ok {
		t.Fatalf("VetModelConsentCommit unexpectedly accepted empty initial file")
	}
}

func TestF0803AC2_FinalReviewAndUnverifiedCLIGating(t *testing.T) {
	t.Parallel()
	consent := strings.Join([]string{
		"# model consent",
		"when\twho\tcli\tkind\tneeded\tstand-in\tanswer",
		"2026-12-27T09:00:00Z\tTester\tagy\treview\tultra\tgemini-4-neon-medium\tyes",
		"2026-12-27T09:00:00Z\tTester\tagy\twriting\theavy\tgemini-helium-medium\tyes",
		"2026-12-27T09:00:00Z\tTester\tkimi\twriting\tultra\tkimi-code-k3.1-pro\tyes",
		"2026-12-27T09:00:00Z\tTester\tkimi\treview\tultra\tkimi-code-k3.1-pro\tyes",
		"",
	}, "\n")
	repo, _ := f0803SetupRepo(t, map[string]string{
		guardutil.ConsentFile: consent,
	})
	agyDir := t.TempDir()
	agyID := "f0803-agy-session"
	agyLog := filepath.Join(agyDir, "brain", agyID, ".system_generated", "logs", "transcript.jsonl")
	if err := os.MkdirAll(filepath.Dir(agyLog), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agyLog, []byte(`{"type":"PLANNER_RESPONSE","status":"DONE","model":"gemini-4-neon-medium"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	agyEnv := append(f0803CleanEnv(), "ANTIGRAVITY_APP_DATA_DIR="+agyDir, "ANTIGRAVITY_CONVERSATION_ID="+agyID)

	// agy design-review/risky (ultra) may substitute heavy (gemini-4-neon-medium).
	code, out, errOut := f0803ExecZN(t, repo, agyEnv, "model", "design-review", "--risk", "risky", "--cli", "agy")
	if code != 0 || !strings.Contains(out, "gemini-4-neon-medium") || !strings.Contains(out, "substituted=yes") {
		t.Fatalf("agy design-review/risky substitute: code=%d out=%q err=%q", code, out, errOut)
	}

	// Substitution NEVER replaces final-review.
	code, out, errOut = f0803ExecZN(t, repo, agyEnv, "model", "final-review", "--risk", "risky", "--cli", "agy")
	if code != 1 {
		t.Fatalf("agy final-review/risky must never substitute (want exit 1): code=%d out=%q err=%q", code, out, errOut)
	}

	// Unverified CLI (kimi) is blocked from final-review and BOTH substituted and direct ultra (including bare alias).
	kimiUltraTOML := strings.Replace(f0803ModelsTOML, "heavy = { model = \"kimi-code-k3.1-pro\" }", "heavy = { model = \"kimi-code-k3.1-pro\" }\nultra = { model = \"kimi-code-k3.1-pro\" }", 1)
	kimiRepo, _ := f0803SetupRepo(t, map[string]string{
		".models.toml":        kimiUltraTOML,
		guardutil.ConsentFile: consent,
	})
	for _, args := range [][]string{
		{"model", "final-review", "--risk", "normal", "--cli", "kimi"},
		{"model", "design-review", "--risk", "risky", "--cli", "kimi"},
		{"model", "ultra", "--cli", "kimi"},
	} {
		code, out, errOut = f0803ExecZN(t, kimiRepo, f0803CleanEnv(), args...)
		if code != 1 {
			t.Fatalf("kimi %v must be blocked (want exit 1): code=%d out=%q err=%q", args, code, out, errOut)
		}
	}

	// Stale stand-in row (stand-in ID does not match current gapRank - 1) is rejected.
	staleRepo, _ := f0803SetupRepo(t, map[string]string{
		guardutil.ConsentFile: "# model consent\nwhen\twho\tcli\tkind\tneeded\tstand-in\tanswer\n2026-12-27T09:00:00Z\tTester\tagy\treview\tultra\tgemini-4-neon-low\tyes\n",
	})
	code, _, errOut = f0803ExecZN(t, staleRepo, agyEnv, "model", "design-review", "--risk", "risky", "--cli", "agy")
	if code != 1 {
		t.Fatalf("stale stand-in consent must be rejected (want exit 1): code=%d err=%q", code, errOut)
	}

	// Revoking "yes" with a newer "no" row denies substitution.
	revokedRepo, _ := f0803SetupRepo(t, map[string]string{
		guardutil.ConsentFile: "# model consent\nwhen\twho\tcli\tkind\tneeded\tstand-in\tanswer\n2026-12-27T09:00:00Z\tTester\tagy\treview\tultra\tgemini-4-neon-medium\tyes\n2026-12-27T09:05:00Z\tTester\tagy\treview\tultra\tgemini-4-neon-medium\tno\n",
	})
	code, _, errOut = f0803ExecZN(t, revokedRepo, agyEnv, "model", "design-review", "--risk", "risky", "--cli", "agy")
	if code != 1 {
		t.Fatalf("yes->no revoked consent must be rejected (want exit 1): code=%d err=%q", code, errOut)
	}

	// All four verified CLIs remain in SessionReadCLIs.
	for _, cliName := range []string{"claude", "grok", "agy", "agent"} {
		if !guardutil.SessionReadCLIs[cliName] {
			t.Fatalf("SessionReadCLIs missing verified CLI %q", cliName)
		}
	}

	// Cross-CLI quota fallthrough (FallbackSpecsAt) never downgrades via consent.
	layer, err := guardutil.Parse(f0803ModelsTOML+"\n[dispatch]\nfallthrough = true\nfallbacks = [\"agy\"]\n", ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	fbs, err := guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{layer}, "claude", "design-review", "risky", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, fb := range fbs {
		if fb.Substituted {
			t.Fatalf("FallbackSpecsAt must not substitute via consent: %+v", fb)
		}
	}

	// Malformed model-consent.md fails closed.
	badRepo, _ := f0803SetupRepo(t, map[string]string{
		guardutil.ConsentFile: "not a consent ledger\n",
	})
	code, _, errOut = f0803ExecZN(t, badRepo, f0803CleanEnv(), "model", "design", "--risk", "normal", "--cli", "agy")
	if code != 2 || !strings.Contains(errOut, "model-consent.md") {
		t.Fatalf("malformed consent must fail closed (exit 2): code=%d err=%q", code, errOut)
	}
}

func TestF0803AC3_SubstitutionRecording(t *testing.T) {
	t.Parallel()
	consent := strings.Join([]string{
		"# model consent",
		"when\twho\tcli\tkind\tneeded\tstand-in\tanswer",
		"2026-12-27T09:00:00Z\tTester\tgrok\twriting\theavy\tgrok-4.7-high\tyes",
		"",
	}, "\n")
	repo, _ := f0803SetupRepo(t, map[string]string{
		guardutil.ConsentFile:                    consent,
		".trackers/z-nile/issues/f0010/f0010.md": "---\nid: f0010\ntype: feature\ntitle: Demo\nslug: demo\nrisk: normal\ndesign: ready\nstatus: prepared-a-b-c\n---\n# f0010\n",
	})

	// Read-only zn model reports substitution metadata without mutating guesses.md.
	code, out, errOut := f0803ExecZN(t, repo, f0803CleanEnv(), "model", "design", "--for", "f0010", "--cli", "grok")
	if code != 0 || !strings.Contains(out, "substituted=yes") || !strings.Contains(out, "substituted-from=heavy") || !strings.Contains(out, "stand-in=light") {
		t.Fatalf("zn model design --for f0010 --cli grok: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(repo, ".trackers/z-nile/issues/f0010/guesses.md")); err == nil {
		t.Fatalf("read-only zn model must not create guesses.md")
	}

	// End-to-end substituted `zn spend` on a worktree branch records the substitution note.
	wt := filepath.Join(t.TempDir(), "wt-spend")
	f0803GitOut(t, repo, "worktree", "add", "-q", "-b", "prep-f0010", wt, "main")
	home := t.TempDir()
	sessID := "11111111-2222-3333-4444-555555555555"
	sessDir := filepath.Join(home, ".grok", "agent-host", "sessions", sessID)
	if err := os.MkdirAll(sessDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessDir, "grok-session-model"), []byte("grok-4.7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	grokEnv := append(f0803CleanEnv(), "HOME="+home, "ZN_CLI=grok", "GROK_SESSION_ID="+sessID)
	code, out, errOut = f0803ExecZN(t, wt, grokEnv, "spend", "f0010", "--phase", "prep", "--model", "grok-4.7-high", "--note", "draft")
	if code != 0 {
		t.Fatalf("zn spend f0010 failed: code=%d out=%q err=%q", code, out, errOut)
	}
	wantNote := "(substituted: grok-4.7-high for heavy via light)"
	treeList := f0803GitOut(t, wt, "ls-tree", "-r", "--name-only", "refs/zn/state/spend")
	foundSpend := false
	for _, entry := range strings.Split(treeList, "\n") {
		if entry == "" || !strings.Contains(entry, "f0010") {
			continue
		}
		if body, ok := f0803GitShow(t, wt, "refs/zn/state/spend:"+entry); ok && strings.Contains(body, wantNote) {
			foundSpend = true
			break
		}
	}
	if !foundSpend {
		t.Fatalf("refs/zn/state/spend for f0010 missing %q (tree=%q)", wantNote, treeList)
	}

	// End-to-end substituted `zn commit` records note on commit + spend row and deduplicates guesses.md.
	cRepo, _ := f0803SetupRepo(t, map[string]string{
		guardutil.ConsentFile:                           consent,
		".trackers/z-nile/issues/active/f0010/f0010.md": "---\nid: f0010\ntype: feature\ntitle: Demo\nslug: demo\nraft: R0010\nrisk: risky\ndesign: ready\nstatus: active-a-b-c\n---\n# f0010\n",
		".trackers/z-nile/rafts/active/R0010/R0010.md":  "---\nid: R0010\ntype: feature\ntitle: Demo\nslug: demo\nissues: [f0010]\nrisk: risky\ndesign: ready\nstatus: active-a-b-c\n---\n# R0010\n",
	})
	cWT := filepath.Join(t.TempDir(), "wt-commit")
	f0803GitOut(t, cRepo, "worktree", "add", "-q", "-b", "R0010/1/f0010", cWT, "main")
	if err := os.WriteFile(filepath.Join(cWT, "work.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = f0803ExecZN(t, cWT, grokEnv, "commit", "-m", "f0010: first change")
	if code != 0 {
		t.Fatalf("first zn commit failed: code=%d out=%q err=%q", code, out, errOut)
	}
	msg1 := f0803GitOut(t, cWT, "log", "-1", "--format=%B")
	if !strings.Contains(msg1, wantNote) {
		t.Fatalf("commit message missing %q:\n%s", wantNote, msg1)
	}
	guessPath := filepath.Join(cWT, ".trackers/z-nile/issues/active/f0010/guesses.md")
	guess1, err := os.ReadFile(guessPath)
	if err != nil || !strings.Contains(string(guess1), "grok-4.7-high") {
		t.Fatalf("expected substitution guess after zn commit, got err=%v body=%q", err, string(guess1))
	}
	if err := os.WriteFile(filepath.Join(cWT, "work.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = f0803ExecZN(t, cWT, grokEnv, "commit", "-m", "f0010: second change")
	if code != 0 {
		t.Fatalf("second zn commit failed: code=%d out=%q err=%q", code, out, errOut)
	}
	guess2, err := os.ReadFile(guessPath)
	if err != nil || string(guess2) != string(guess1) {
		t.Fatalf("duplicate substitution guess was not deduplicated:\nfirst:\n%s\nsecond:\n%s", string(guess1), string(guess2))
	}

	// SubstitutionNote stays empty for non-substituted specs.
	if got := guardutil.SubstitutionNote(guardutil.Spec{Model: "grok-4.7", Effort: "high"}); got != "" {
		t.Fatalf("non-substituted SubstitutionNote = %q, want empty", got)
	}
}

func TestF0803AC5_ApprovalModeBoth(t *testing.T) {
	t.Parallel()
	if got := trackerfmt.ApprovalRank("both"); got != 3 {
		t.Fatalf("ApprovalRank(both) = %d, want 3", got)
	}
	v1 := trackerfmt.EvalApprovalWaiting(trackerfmt.ApprovalWaitInput{Stage: "prepared", Mode: "both", Approval: "none"})
	if v1.State != "waits" {
		t.Fatalf("both pre-code unapproved verdict = %+v, want waits", v1)
	}
	v2 := trackerfmt.EvalApprovalWaiting(trackerfmt.ApprovalWaitInput{Stage: "built", Mode: "both", Approval: "holds", PostCodeApproved: false})
	if v2.State != "waits" {
		t.Fatalf("both built without post-code approval verdict = %+v, want waits", v2)
	}
	v3 := trackerfmt.EvalApprovalWaiting(trackerfmt.ApprovalWaitInput{Stage: "built", Mode: "both", Approval: "holds", PostCodeApproved: true})
	if v3.State != "clear" {
		t.Fatalf("both built with post-code approval verdict = %+v, want clear", v3)
	}
}
