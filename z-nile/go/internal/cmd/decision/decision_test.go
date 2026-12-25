package decision

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func setupFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	mustWrite(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "f0010", "f0010.md"), "---\nid: f0010\ntype: feature\ntitle: Demo\nslug: demo\nstatus: new-a-b-c\n---\n\n# f0010: Demo\n")
	mustWrite(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "f0010", "guesses.md"), "# guesses\n- G1 (design, 2026-12-22): storage. Chose: file. Why: simple vs db.\n")
	mustWrite(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "done", "f0020", "f0020.md"), "---\nid: f0020\ntype: feature\ntitle: Done\nslug: done\nstatus: done\n---\n\n# f0020: Done\n")
	return dir
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func runCLI(dir string, args ...string) (code int, stdout, stderr string) {
	var out, errBuf bytes.Buffer
	env := guardutil.Env{
		RepoRoot: dir,
		Environ:  []string{"ZN_LIVE=off"},
		Stdout:   &out,
		Stderr:   &errBuf,
	}
	code = Run(context.Background(), env, args)
	return code, out.String(), errBuf.String()
}

func TestDecisionHelpAndValidation(t *testing.T) {
	t.Parallel()
	dir := setupFixture(t)

	if code, out, _ := runCLI(dir, "--help"); code != 0 || !strings.Contains(out, "usage: decision") {
		t.Fatalf("--help failed: code=%d out=%q", code, out)
	}
	if code, _, stderr := runCLI(dir, "check", "f0010"); code == 0 || !strings.Contains(stderr, "no decisions.md") {
		t.Fatalf("expected missing decisions.md error, got code=%d err=%q", code, stderr)
	}
	if code, _, stderr := runCLI(dir, "add", "R0001", "--stage", "idea", "--title", "T", "--trigger", "choice", "--choice", "a", "--alternatives", "b", "--pros", "c", "--cons", "d"); code == 0 || !strings.Contains(stderr, "not an issue ID") {
		t.Fatalf("expected raft ID refusal, got code=%d err=%q", code, stderr)
	}
	if code, _, stderr := runCLI(dir, "none", "f0020"); code == 0 || !strings.Contains(stderr, "done") {
		t.Fatalf("expected done issue refusal, got code=%d err=%q", code, stderr)
	}
}

func TestDecisionLifecycleAndJSON(t *testing.T) {
	t.Parallel()
	dir := setupFixture(t)

	if code, out, stderr := runCLI(dir, "none", "f0010"); code != 0 {
		t.Fatalf("none failed: code=%d out=%q err=%q", code, out, stderr)
	}
	if code, out, stderr := runCLI(dir, "show", "f0010", "--json"); code != 0 {
		t.Fatalf("show --json sentinel failed: code=%d out=%q err=%q", code, out, stderr)
	} else {
		var p showPayload
		if err := json.Unmarshal([]byte(out), &p); err != nil {
			t.Fatalf("invalid json: %v\n%s", err, out)
		}
		if p.ID != "f0010" || !p.None || p.Entries == nil || len(p.Entries) != 0 {
			t.Fatalf("unexpected sentinel payload: %+v", p)
		}
	}
	if code, out, stderr := runCLI(dir, "check", "f0010"); code != 0 || !strings.Contains(out, "no interesting choices") {
		t.Fatalf("check sentinel failed: code=%d out=%q err=%q", code, out, stderr)
	}

	if code, _, stderr := runCLI(dir, "add", "f0010",
		"--stage", "design",
		"--title", "Use file",
		"--trigger", "guess",
		"--choice", "Keep sibling file",
		"--alternatives", "Extend guesses.md",
		"--pros", "No break",
		"--cons", "Extra file",
		"--ref", "G9",
	); code == 0 || !strings.Contains(stderr, "G9") {
		t.Fatalf("expected unknown ref G9 refusal, got code=%d err=%q", code, stderr)
	}

	if code, out, stderr := runCLI(dir, "add", "f0010",
		"--stage", "design",
		"--title", "Use file",
		"--trigger", "guess",
		"--choice", "Keep sibling file",
		"--alternatives", "Extend guesses.md",
		"--pros", "No break",
		"--cons", "Extra file",
		"--ref", "G1",
	); code != 0 || !strings.Contains(out, "D1") {
		t.Fatalf("add failed: code=%d out=%q err=%q", code, out, stderr)
	}
	if code, _, _ := runCLI(dir, "none", "f0010"); code == 0 {
		t.Fatalf("expected none to refuse overwriting D1")
	}
	if code, out, stderr := runCLI(dir, "check", "f0010"); code != 0 || !strings.Contains(out, "1 decisions") {
		t.Fatalf("check D1 failed: code=%d out=%q err=%q", code, out, stderr)
	}
}

func TestDecisionUnreadableFileFailsClosed(t *testing.T) {
	t.Parallel()
	t.Run("directory at decisions.md", func(t *testing.T) {
		t.Parallel()
		dir := setupFixture(t)
		decPath := filepath.Join(dir, ".trackers", "z-nile", "issues", "f0010", "decisions.md")
		if err := os.Mkdir(decPath, 0o755); err != nil {
			t.Fatalf("mkdir decisions.md: %v", err)
		}
		if code, _, stderr := runCLI(dir, "add", "f0010",
			"--stage", "design", "--title", "Dir test", "--trigger", "choice",
			"--choice", "a", "--alternatives", "b", "--pros", "c", "--cons", "d",
		); code == 0 || stderr == "" {
			t.Fatalf("expected add to fail on directory decisions.md, got code=%d err=%q", code, stderr)
		}
		if code, _, stderr := runCLI(dir, "none", "f0010"); code == 0 || stderr == "" {
			t.Fatalf("expected none to fail on directory decisions.md, got code=%d err=%q", code, stderr)
		}
		info, err := os.Stat(decPath)
		if err != nil || !info.IsDir() {
			t.Fatalf("expected directory at decisions.md to remain untouched: info=%v err=%v", info, err)
		}
	})
	t.Run("unreadable file", func(t *testing.T) {
		t.Parallel()
		if os.Geteuid() == 0 {
			t.Skip("chmod 000 is readable by root")
		}
		dir := setupFixture(t)
		decPath := filepath.Join(dir, ".trackers", "z-nile", "issues", "f0010", "decisions.md")
		orig := "# decisions\n\n## D1 | design | 2026-12-22 | Original\n- Trigger: choice\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: none\n"
		mustWrite(t, decPath, orig)
		if err := os.Chmod(decPath, 0o000); err != nil {
			t.Fatalf("chmod 000: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(decPath, 0o644) })
		if code, _, stderr := runCLI(dir, "add", "f0010",
			"--stage", "implementation", "--title", "Overwrite", "--trigger", "choice",
			"--choice", "x", "--alternatives", "y", "--pros", "p", "--cons", "q",
		); code == 0 || stderr == "" {
			t.Fatalf("expected add to fail on unreadable decisions.md, got code=%d err=%q", code, stderr)
		}
		if code, _, stderr := runCLI(dir, "none", "f0010"); code == 0 || stderr == "" {
			t.Fatalf("expected none to fail on unreadable decisions.md, got code=%d err=%q", code, stderr)
		}
		if err := os.Chmod(decPath, 0o644); err != nil {
			t.Fatalf("restore chmod: %v", err)
		}
		got, err := os.ReadFile(decPath)
		if err != nil || string(got) != orig {
			t.Fatalf("unreadable decisions.md was modified: got=%q err=%v", string(got), err)
		}
	})
}

func TestDecisionMissingAndMalformedRefStagedAndPlainShow(t *testing.T) {
	t.Parallel()
	t.Run("missing and malformed guesses.md for --ref", func(t *testing.T) {
		t.Parallel()
		dir := setupFixture(t)
		guessPath := filepath.Join(dir, ".trackers", "z-nile", "issues", "f0010", "guesses.md")
		if err := os.Remove(guessPath); err != nil {
			t.Fatalf("remove guesses.md: %v", err)
		}
		if code, _, stderr := runCLI(dir, "add", "f0010",
			"--stage", "design", "--title", "Missing guesses", "--trigger", "guess",
			"--choice", "a", "--alternatives", "b", "--pros", "c", "--cons", "d", "--ref", "G1",
		); code == 0 || !strings.Contains(stderr, "cannot read guesses.md") {
			t.Fatalf("expected missing guesses.md refusal, got code=%d err=%q", code, stderr)
		}
		mustWrite(t, guessPath, "not valid guesses format\n")
		if code, _, stderr := runCLI(dir, "add", "f0010",
			"--stage", "design", "--title", "Malformed guesses", "--trigger", "guess",
			"--choice", "a", "--alternatives", "b", "--pros", "c", "--cons", "d", "--ref", "G1",
		); code == 0 || !strings.Contains(stderr, "invalid guesses.md") {
			t.Fatalf("expected malformed guesses.md refusal, got code=%d err=%q", code, stderr)
		}
	})
	t.Run("--staged without open stage", func(t *testing.T) {
		t.Parallel()
		dir := setupFixture(t)
		if code, _, stderr := runCLI(dir, "add", "f0010",
			"--stage", "design", "--title", "No stage", "--trigger", "choice",
			"--choice", "a", "--alternatives", "b", "--pros", "c", "--cons", "d", "--staged",
		); code == 0 || !strings.Contains(stderr, "has no stage") {
			t.Fatalf("expected add --staged refusal, got code=%d err=%q", code, stderr)
		}
		if code, _, stderr := runCLI(dir, "none", "f0010", "--staged"); code == 0 || !strings.Contains(stderr, "has no stage") {
			t.Fatalf("expected none --staged refusal, got code=%d err=%q", code, stderr)
		}
	})
	t.Run("plain markdown show", func(t *testing.T) {
		t.Parallel()
		dir := setupFixture(t)
		if code, out, stderr := runCLI(dir, "none", "f0010"); code != 0 {
			t.Fatalf("none failed: code=%d out=%q err=%q", code, out, stderr)
		}
		if code, out, stderr := runCLI(dir, "show", "f0010"); code != 0 || out != "# decisions\n\nNo interesting choices.\n" {
			t.Fatalf("show sentinel markdown failed: code=%d out=%q err=%q", code, out, stderr)
		}
		if code, out, stderr := runCLI(dir, "add", "f0010",
			"--stage", "design", "--title", "Plain show", "--trigger", "choice",
			"--choice", "Keep sibling file", "--alternatives", "Extend guesses.md",
			"--pros", "No break", "--cons", "Extra file", "--ref", "G1",
		); code != 0 {
			t.Fatalf("add failed: code=%d out=%q err=%q", code, out, stderr)
		}
		if code, out, stderr := runCLI(dir, "show", "f0010"); code != 0 ||
			!strings.HasPrefix(out, "# decisions\n\n## D1 | design | ") ||
			!strings.Contains(out, "| Plain show\n- Trigger: choice\n- Choice: Keep sibling file\n- Alternatives: Extend guesses.md\n- Pros: No break\n- Cons: Extra file\n- Ref: G1\n") {
			t.Fatalf("show entry markdown failed: code=%d out=%q err=%q", code, out, stderr)
		}
	})
}
