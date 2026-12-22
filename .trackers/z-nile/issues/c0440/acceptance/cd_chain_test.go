package c0440_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type agyResponse struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func znBin(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("C0440_ZN"); p != "" {
		return p
	}
	t.Fatal("C0440_ZN must point to the zn binary under test")
	return ""
}

func hookCheck(t *testing.T, harness, command string, monitor bool) (code int, stdout, stderr string) {
	t.Helper()
	zn := znBin(t)
	var payload map[string]any
	if harness == "agy" {
		payload = map[string]any{
			"hookEventName": "PreToolUse",
			"toolCall": map[string]any{
				"name": "run_command",
				"args": map[string]any{
					"CommandLine":       command,
					"WaitMsBeforeAsync": 5000,
				},
			},
			"cwd": "/repo",
		}
	} else {
		toolName := "Bash"
		if monitor {
			toolName = "Monitor"
		}
		payload = map[string]any{
			"tool_name": toolName,
			"cwd":       "/repo",
			"tool_input": map[string]any{
				"command": command,
			},
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	cmd := exec.Command(zn, "hook", "pre-bash")
	cmd.Stdin = bytes.NewReader(raw)
	cmd.Env = append(os.Environ(), "ZN_CHECKOUT="+filepath.Dir(zn))
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run %s hook pre-bash: %v", zn, err)
		}
	}
	return code, outBuf.String(), errBuf.String()
}

func assertCdRefused(t *testing.T, name, command string, monitor bool) {
	t.Helper()
	code, stdout, stderr := hookCheck(t, "claude", command, monitor)
	if code != 2 {
		t.Errorf("claude %s (%q): exit %d, want 2 (stdout=%q stderr=%q)", name, command, code, stdout, stderr)
	} else {
		if !strings.Contains(stderr, "(cd)") {
			t.Errorf("claude %s (%q): stderr missing (cd) rule tag: %q", name, command, stderr)
		}
		if !strings.Contains(stderr, "&&") || !strings.Contains(strings.ToLower(stderr), "absolute path") {
			t.Errorf("claude %s (%q): stderr must advise && and absolute path: %q", name, command, stderr)
		}
	}

	if !monitor {
		acode, aout, aerr := hookCheck(t, "agy", command, false)
		if acode != 0 {
			t.Errorf("agy %s (%q): exit %d, want 0 (stdout=%q stderr=%q)", name, command, acode, aout, aerr)
			return
		}
		var resp agyResponse
		if err := json.Unmarshal([]byte(strings.TrimSpace(aout)), &resp); err != nil {
			t.Errorf("agy %s (%q): bad JSON %q: %v", name, command, aout, err)
			return
		}
		if resp.Decision != "deny" {
			t.Errorf("agy %s (%q): decision=%q, want deny", name, command, resp.Decision)
		}
		if !strings.Contains(resp.Reason, "(cd)") || !strings.Contains(resp.Reason, "&&") || !strings.Contains(strings.ToLower(resp.Reason), "absolute path") {
			t.Errorf("agy %s (%q): reason must name (cd), &&, and absolute path: %q", name, command, resp.Reason)
		}
	}
}

func assertAllowed(t *testing.T, name, command string) {
	t.Helper()
	code, stdout, stderr := hookCheck(t, "claude", command, false)
	if code != 0 || stdout != "" || stderr != "" {
		t.Errorf("claude %s (%q): expected silent exit 0, got exit %d stdout=%q stderr=%q", name, command, code, stdout, stderr)
	}
	acode, aout, aerr := hookCheck(t, "agy", command, false)
	if acode != 0 || aout != "" || aerr != "" {
		t.Errorf("agy %s (%q): expected silent exit 0, got exit %d stdout=%q stderr=%q", name, command, acode, aout, aerr)
	}
}

func TestC0440AC1_RefusedOperatorsAfterCd(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		cmd     string
		monitor bool
	}{
		{"semicolon directly after cd", "cd x; ./zn gate", false},
		{"newline directly after cd", "cd x\n./zn gate", false},
		{"or directly after cd", "cd x || ./zn gate", false},
		{"background operator directly after cd", "cd x & ./zn gate", false},
		{"pipe directly after cd", "cd x | tail -5", false},
		{"semicolon after && step", "cd x && make; ./zn gate", false},
		{"or after && step", "cd x && make || ./zn gate", false},
		{"newline after && step", "cd x && make\n./zn gate", false},
		{"newline with comment after && step", "cd x && make\n# comment\necho next", false},
		{"single & joining commands after && step", "cd x && make & wait", false},
		{"subshell followed by semicolon", "(cd x && make); echo after", false},
		{"subshell followed by or", "(cd x && make) || echo after", false},
		{"subshell followed by newline", "(cd x && make)\necho after", false},
		{"nested subshell followed by semicolon", "( (cd x && make) ); echo after", false},
		{"brace group followed by semicolon", "{ cd x && make }; echo after", false},
		{"semicolon inside subshell after cd", "cd x && (make; echo after)", false},
		{"pipe directly after second cd", "cd x && make && cd y | tail -5", false},
		{"cd after line continuation with semicolon", "echo hi && \\\ncd x; echo after", false},
		{"indented cd after line continuation with semicolon", "echo hi && \\\n  cd x; echo after", false},
		{"second cd after line continuation with direct pipe", "cd x && make && \\\ncd y | tail -5", false},
		{"command prefix cd with semicolon", "command cd x; echo hi", false},
		{"nested sh -c with cd and semicolon", `sh -c 'cd x; echo hi'`, false},
		{"command substitution with cd and semicolon", `echo $(cd x; echo hi)`, false},
		{"shell heredoc with cd and semicolon", "cd x && bash <<EOF\ncd y; echo hi\nEOF", false},
		{"monitor mode still refuses semicolon after cd", "cd x && while true; do date; sleep 1; done", true},
		{"cd || exit non-goal refused", "cd x || exit 1", false},
	}
	for _, tc := range cases {
		assertCdRefused(t, tc.name, tc.cmd, tc.monitor)
	}
}

func TestC0440AC2_AllowedAndChainsAndPipes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		cmd  string
	}{
		{"unbroken && chain", "cd x && make && ./zn gate"},
		{"pipe inside && step", "cd x && make | tail -5"},
		{"pipe-and inside && step", "cd x && make |& tail -5"},
		{"multiple && steps with pipe", "cd x && echo a | grep a && make"},
		{"multiple cd steps joined by &&", "cd x && make && cd y && echo ok"},
		{"semicolon before cd", "echo hi; cd x && make"},
		{"subshell joined by &&", "(cd x && make) && echo ok"},
		{"brace group joined by &&", "{ cd x && make } && echo ok"},
		{"redirections 2>&1 and &>log", "cd x && make 2>&1 | tail -5 && make &>log"},
		{"trailing newline with no second command", "cd x\n"},
		{"trailing semicolon with no second command", "cd x && make;"},
		{"comment with semicolon after cd step", "cd x && echo ok # a; b"},
		{"line continuation after &&", "cd x && make && \\\necho ok"},
		{"cd after line continuation joined by &&", "echo hi && \\\ncd x && make"},
	}
	for _, tc := range cases {
		assertAllowed(t, tc.name, tc.cmd)
	}
}

func TestC0440AC3_QuotedAndHeredocOperatorsIgnored(t *testing.T) {
	t.Parallel()
	allowed := []struct {
		name string
		cmd  string
	}{
		{"semicolon in double quotes", `cd x && git commit -m "fix; tidy"`},
		{"operators in single quotes", `cd x && echo 'a; b || c & d'`},
		{"newline in double quotes", "cd x && git commit -m \"line1\nline2\""},
		{"command substitution without cd", `cd x && echo $(echo a; echo b)`},
		{"unquoted heredoc body", "cd x && cat > f <<EOF\na; b\nc || d\ne & f\nEOF"},
		{"single-quoted heredoc body with trailing newline", "cd x && cat > f <<'EOF'\na; b\nc || d\ne & f\nEOF\n"},
		{"tab-stripped heredoc body", "cd x && cat > f <<-EOF\n\ta; b\n\tEOF"},
		{"cd mention inside quotes", `echo "cd x; make" && echo ok`},
	}
	for _, tc := range allowed {
		assertAllowed(t, tc.name, tc.cmd)
	}

	assertCdRefused(t, "command on new line after heredoc terminator", "cd x && cat > f <<EOF\na; b\nEOF\necho after", false)
}
