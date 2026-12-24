package doctor

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func TestParseGoMinorAndVerifier(t *testing.T) {
	t.Parallel()
	maj, min, ok := ParseGoMinor("go1.24.2")
	if !ok || maj != 1 || min != 24 {
		t.Fatalf("ParseGoMinor failed: %d.%d ok=%v", maj, min, ok)
	}
	valid := `---
name: verifier
description: Read-only verifier
subagent: true
mainAgent: false
commandExecutionPolicy: sandbox
tools:
  - read_file
  - run_command
---
`
	if probs := CheckVerifier(valid, true); len(probs) != 0 {
		t.Fatalf("expected valid verifier, got %v", probs)
	}
	bad := `---
name: verifier
description: Bad
subagent: true
mainAgent: false
commandExecutionPolicy: sandbox
tools:
  - write_file
  - run_command
---
`
	if probs := CheckVerifier(bad, true); len(probs) == 0 || !strings.Contains(strings.Join(probs, ";"), "forbidden or unknown tool write_file") {
		t.Fatalf("expected forbidden tool error, got %v", probs)
	}
}

func TestDoctorUsageAndParity(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, map[string][]string{"--parity": {"true"}, "--models": {"true"}}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 || !strings.Contains(errBuf.String(), "usage: ./zn doctor [--parity] [--models]") {
		t.Fatalf("expected usage error, got code=%d stderr=%q", code, errBuf.String())
	}

	// Missing files in empty dir fails parity cleanly with 3 checks.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), nil, map[string][]string{"--parity": {"true"}}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("expected parity fail on empty dir, got %d", code)
	}
	got := out.String()
	for _, want := range []string{"FAIL parity:skills:", "FAIL parity:hooks:", "FAIL parity:verifier:", "doctor: failed (3 failures, 0 warnings)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestNormClaudeCmdAndQuotedParityHooks(t *testing.T) {
	t.Parallel()
	want := "$CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh"
	for _, in := range []string{
		`"$CLAUDE_PROJECT_DIR"/scripts/hooks/pre-bash.sh`,
		`"$CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh"`,
		`$CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh`,
	} {
		if got := normClaudeCmd(in); got != want {
			t.Errorf("normClaudeCmd(%q) = %q, want %q", in, got, want)
		}
	}

	claudeQuoted := `{"hooks":{"PreToolUse":[{"matcher":"Bash|Monitor","hooks":[{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/pre-bash.sh"}]}],"PostToolUse":[{"matcher":"Edit|Write|MultiEdit","hooks":[{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/post-edit.sh"}]}],"SessionEnd":[{"hooks":[{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/session-end.sh"}]}]}}`
	agentsHooks := `{"default":{"PreToolUse":[{"matcher":"run_command","hooks":[{"type":"command","command":"../scripts/hooks/pre-bash.sh"}]}],"PostToolUse":[{"matcher":"write_to_file|replace_file_content|multi_replace_file_content|edit_file|write_file","hooks":[{"type":"command","command":"../scripts/hooks/post-edit.sh"}]}],"PreInvocation":[{"type":"command","command":"../scripts/hooks/post-edit.sh"}],"Stop":[{"type":"command","command":"../scripts/hooks/session-end.sh"}]}}`
	verifier := "---\nname: verifier\ndescription: Read-only verifier\nsubagent: true\nmainAgent: false\ncommandExecutionPolicy: sandbox\ntools:\n  - read_file\n  - run_command\n---\n"
	rep := EvaluateParity(ParityInput{
		SkillCount:        1,
		ClaudeSettings:    claudeQuoted,
		HasClaudeSettings: true,
		AgentsHooks:       agentsHooks,
		HasAgentsHooks:    true,
		HookScriptsPresent: map[string]bool{
			"scripts/hooks/pre-bash.sh":    true,
			"scripts/hooks/post-edit.sh":   true,
			"scripts/hooks/session-end.sh": true,
		},
		VerifierDoc:    verifier,
		HasVerifierDoc: true,
	})
	if !rep.OK || rep.Failures != 0 {
		t.Fatalf("expected quoted .claude/settings.json parity to pass, got:\n%s", Format(rep))
	}
}

func TestDoctorModelsRelativePathAnchorsAtOptsDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	binDir := filepath.Join(dir, ".cache", "relbin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	modelsToml := `[clis.agy]
light = { model = "gemini-4-hydrogen-high" }

[activities.idea]
all = "light"
max_tokens = 100000
[activities.idea-challenge]
all = "light"
max_tokens = 100000
[activities.design]
all = "light"
max_tokens = 100000
[activities.design-review]
all = "light"
max_tokens = 100000
[activities.raft]
all = "light"
max_tokens = 100000
[activities.raft-review]
all = "light"
max_tokens = 100000
[activities.code]
all = "light"
max_tokens = 100000
[activities.final-review]
all = "light"
max_tokens = 100000
[activities.approve]
all = "light"
max_tokens = 100000
`
	if err := os.WriteFile(filepath.Join(dir, ".models.toml"), []byte(modelsToml), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeAgy := filepath.Join(binDir, "agy")
	if err := os.WriteFile(fakeAgy, []byte("#!/usr/bin/env bash\nprintf 'gemini-4-hydrogen-high\\tH high\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, map[string][]string{"--models": {"true"}}, query.Options{
		Dir:    dir,
		Env:    []string{"PATH=.cache/relbin:/usr/bin:/bin"},
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(out.String(), "OK   models:live:agy:") {
		t.Fatalf("doctor --models with relative PATH under opts.Dir failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}

func TestZnCheck(t *testing.T) {
	t.Parallel()
	sha1 := "1111111111111111111111111111111111111111"
	sha2 := "2222222222222222222222222222222222222222"
	cases := []struct {
		name       string
		bin        string
		version    string
		originSHA  string
		wantStatus string
		wantSub    string
	}{
		{"missing zn", "", "", sha1, "fail", "zn not found on PATH: run ./zn install (see SETUP.md)"},
		{"no origin/main skips freshness", "/usr/local/bin/zn", "", "", "ok", "origin/main unavailable; freshness not checked"},
		{"unstamped zn fails closed", "/usr/local/bin/zn", "zn dev darwin/arm64\n", sha1, "fail", "has no z-nile commit stamp"},
		{"stale zn fails", "/usr/local/bin/zn", "zn " + sha1[:12] + " darwin/arm64 z-nile " + sha1 + "\n", sha2, "fail", "is out of date"},
		{"current full sha passes", "/usr/local/bin/zn", "zn " + sha2[:12] + " darwin/arm64 z-nile " + sha2 + "\n", sha2, "ok", sha2[:12]},
		{"current short sha passes", "/usr/local/bin/zn", "zn " + sha2[:12] + " darwin/arm64\n", sha2, "ok", sha2[:12]},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := znCheck(c.bin, c.version, c.originSHA)
			if got.Name != "prereq:zn" || got.Status != c.wantStatus || !strings.Contains(got.Detail, c.wantSub) {
				t.Fatalf("znCheck(%q, %q, %q) = %+v, want status=%s detail containing %q", c.bin, c.version, c.originSHA, got, c.wantStatus, c.wantSub)
			}
		})
	}
}
