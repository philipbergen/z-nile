package c0256_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	fxItems        = ".trackers/z-nile/issues/"
	fxRegistryText = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n"
	fxModelsText   = `[dispatch]
auto_merge = ["prep"]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
light = { model = "claude-light", effort = "medium" }
heavy = { model = "claude-heavy", effort = "high" }
[clis.grok]
light = { model = "grok-light", effort = "high" }
[activities.idea]
max_tokens = 500000
all = "light"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 500000
all = "heavy"
[activities.design-review]
max_tokens = 500000
all = "heavy"
[activities.raft]
max_tokens = 500000
all = "heavy"
[activities.raft-review]
max_tokens = 500000
all = "heavy"
[activities.code]
max_tokens = 500000
all = "heavy"
[activities.final-review]
max_tokens = 500000
all = "heavy"
[activities.approve]
max_tokens = 500000
all = "heavy"
[rounds]
idea = 1
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }
`
	fxCheckText = "#!/usr/bin/env bash\ncheck \"AC1: it holds\" true\nfinish\n"
	fxFakeCLI   = `#!/bin/sh
set -eu
name="${FAKE_CLI:-$(basename "$0")}"
n=1
while [ -e "$FAKE_DIR/call-$n.txt" ]; do n=$((n+1)); done
{
  printf 'cli=%s\n' "$name"
  printf 'dispatch_dir=%s\n' "${ZN_DISPATCH_DIR:-}"
  printf 'cwd=%s\n' "$(pwd)"
  if [ -n "${ZN_DISPATCH_DIR:-}" ] && [ -d "$ZN_DISPATCH_DIR/exchange" ]; then
    printf 'exchange=%s\n' "$(ls -1 "$ZN_DISPATCH_DIR/exchange" 2>/dev/null | tr '\n' ' ')"
    for f in "$ZN_DISPATCH_DIR/exchange/"*.md; do
      [ -f "$f" ] || continue
      printf -- '--- %s\n' "$(basename "$f")"
      cat "$f"
      printf '\n'
    done
  fi
  printf 'prompt<<EOF\n'
  prev=""
  for a in "$@"; do
    if [ "$prev" = "-p" ]; then printf '%s' "$a"; fi
    prev="$a"
  done
  printf '\nEOF\n'
} > "$FAKE_DIR/call-$n.txt"
printf '%s\n' "$name" >> "$FAKE_DIR/cli-order.txt"
if [ -f "$FAKE_DIR/step-$n.sh" ]; then
  sh "$FAKE_DIR/step-$n.sh"
elif [ -f "$FAKE_DIR/step.sh" ]; then
  sh "$FAKE_DIR/step.sh"
fi
mode="ok"
if [ -f "$FAKE_DIR/mode-$n" ]; then
  mode="$(cat "$FAKE_DIR/mode-$n")"
elif [ -f "$FAKE_DIR/mode" ]; then
  mode="$(cat "$FAKE_DIR/mode")"
fi
case "$mode" in
  ok)
    if [ "$name" = "grok" ]; then
      printf '{"type":"end","usage":{"input_tokens":50,"output_tokens":50}}\n'
    else
      printf '{"type":"result","subtype":"success","is_error":false,"result":"done","usage":{"input_tokens":60,"cache_creation_input_tokens":20,"cache_read_input_tokens":10,"output_tokens":20}}\n'
    fi
    exit 0
    ;;
  quota)
    if [ "$name" = "grok" ]; then
      printf '{"type":"error","message":"rate limit exceeded"}\n'
    else
      printf '{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","rateLimitType":"five_hour","resetsAt":"2026-12-27T00:00:00Z"}}\n'
    fi
    exit 1
    ;;
  fail)
    printf '{"type":"result","subtype":"error","is_error":true,"result":"boom","usage":{"input_tokens":10,"output_tokens":5}}\n'
    exit 1
    ;;
  models)
    exit 0
    ;;
esac
`
)

type fx struct {
	t       *testing.T
	base    string
	main    string
	origin  string
	other   string
	fake    string
	znBin   string
	realGit string
	env     []string
}

func fxIssueDoc(id, status, design string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Item %s\nslug: item-%s\nraft: \ndepends_on: []\nemergent: false\ndesign: %s\ncreated: 2026-01-02\nidea: challenged\nrisk: normal\nsize: 40\nstatus: %s\n---\n\n# %s: Item %s\n\n## Open to the human\nnone\n",
		id, id, id, design, status, id, id)
}

func newFX(t *testing.T) *fx {
	t.Helper()
	bin := os.Getenv("ZN_TEST_BIN")
	if bin == "" {
		t.Fatal("ZN_TEST_BIN is required (set by check.sh)")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &fx{
		t:      t,
		base:   base,
		main:   filepath.Join(base, "main"),
		origin: filepath.Join(base, "origin.git"),
		other:  filepath.Join(base, "other"),
		fake:   filepath.Join(base, "fake"),
		znBin:  bin,
	}
	// Also copy z-nile/bin wrappers from ZN_ROOT if available so dispatch can put z-nile/bin first on PATH.
	realGit := findRealGit()
	znRoot := os.Getenv("ZN_ROOT")
	if znRoot != "" {
		wrapDir := filepath.Join(f.main, "z-nile", "bin")
		f.mkdir(wrapDir)
		for _, tool := range []string{"git", "gh"} {
			src := filepath.Join(znRoot, "z-nile", "bin", tool)
			if data, rerr := os.ReadFile(src); rerr == nil {
				f.writeExec(filepath.Join(wrapDir, tool), string(data))
			}
		}
	}
	f.write(filepath.Join(f.main, ".gitignore"), ".cache/\n.worktree/\n")
	f.write(filepath.Join(f.main, ".models.toml"), fxModelsText)
	f.write(filepath.Join(f.main, "z-nile/projects.toml"), fxRegistryText)
	f.write(filepath.Join(f.main, "z-nile/lib/x.sh"), "# x\n")
	f.write(filepath.Join(f.main, ".trackers/next"), "issue 30 amber-walrus-copper\nraft 30 brisk-otter-quiet\n")
	f.write(filepath.Join(f.main, ".trackers/demo/issues/.gitkeep"), "")
	f.write(filepath.Join(f.main, fxItems+"c0010/c0010.md"), fxIssueDoc("c0010", "new-amber-walrus-copper", "draft"))
	f.writeExec(filepath.Join(f.main, fxItems+"c0010/check.sh"), fxCheckText)
	f.write(filepath.Join(f.main, fxItems+"c0011/c0011.md"), fxIssueDoc("c0011", "new-quiet-lucky-otter", "draft"))
	f.writeExec(filepath.Join(f.main, fxItems+"c0011/check.sh"), fxCheckText)
	f.writeExec(filepath.Join(f.main, ".cache/bin/claude"), fxFakeCLI)
	f.writeExec(filepath.Join(f.main, ".cache/bin/grok"), "#!/bin/sh\nif [ \"${1:-}\" = \"models\" ]; then\n  printf '  - grok-light\\n'\n  exit 0\nfi\nFAKE_CLI=grok exec \""+filepath.Join(f.main, ".cache/bin/claude")+"\" \"$@\"\n")
	f.write(filepath.Join(f.base, "token"), "agent-token\n")
	f.mkdir(f.fake)
	// Also put a thin zn wrapper in fixture main checkout that execs ZN_TEST_BIN with ZN_LAUNCHER_TOP.
	f.writeExec(filepath.Join(f.main, "zn"), "#!/bin/sh\ntop=\"$(cd \"$(dirname \"$0\")\" && pwd -P)\"\nZN_LAUNCHER_TOP=\"$top\" exec \""+bin+"\" \"$@\"\n")

	f.env = []string{
		"HOME=" + filepath.Join(f.base, "home"),
		"PATH=" + filepath.Join(f.main, ".cache/bin") + ":" + cleanPATH(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_AGENT_TOKEN_FILE=" + filepath.Join(f.base, "token"),
		"ZN_LIVE=off",
		"ZN_MODEL_PREFLIGHT_CACHE=off",
		"ZN_MODEL_PREFLIGHT_CACHE_DIR=" + filepath.Join(f.base, "preflight"),
		"FAKE_DIR=" + f.fake,
		"ZN_GO_BIN=" + bin,
		"ZN_REAL_GIT=" + realGit,
	}
	f.realGit = realGit
	f.mkdir(filepath.Join(f.base, "home"))
	f.git(f.main, "init", "-q", "-b", "main")
	f.git(f.main, "add", "-A")
	f.git(f.main, "commit", "-q", "-m", "seed")
	f.git(f.base, "clone", "-q", "--bare", f.main, f.origin)
	f.git(f.main, "remote", "add", "origin", f.origin)
	f.git(f.main, "fetch", "-q", "origin")
	f.git(f.main, "branch", "-q", "--set-upstream-to=origin/main", "main")
	f.git(f.base, "clone", "-q", f.origin, f.other)
	return f
}

func isWrapperDir(p string) bool {
	c := filepath.ToSlash(filepath.Clean(p))
	return c == "z-nile/bin" || strings.HasSuffix(c, "/z-nile/bin")
}

func cleanPATH() string {
	var out []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p != "" && !isWrapperDir(p) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return "/usr/bin:/bin"
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

func findRealGit() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		if info, err := os.Stat(g); err == nil && !info.IsDir() {
			return g
		}
	}
	for _, p := range filepath.SplitList(cleanPATH()) {
		cand := filepath.Join(p, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func (f *fx) mkdir(p string) {
	f.t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) write(p, body string) {
	f.t.Helper()
	f.mkdir(filepath.Dir(p))
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) writeExec(p, body string) {
	f.t.Helper()
	f.mkdir(filepath.Dir(p))
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) read(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(b)
}

func (f *fx) exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func (f *fx) git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command(f.realGit, args...)
	cmd.Dir = dir
	cmd.Env = f.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *fx) pushOther(msg string, files map[string]string) string {
	f.t.Helper()
	f.git(f.other, "fetch", "-q", "origin")
	f.git(f.other, "reset", "-q", "--hard", "origin/main")
	for rel, body := range files {
		f.write(filepath.Join(f.other, rel), body)
	}
	f.git(f.other, "add", "-A")
	f.git(f.other, "commit", "-q", "-m", msg)
	sha := f.git(f.other, "rev-parse", "HEAD")
	f.git(f.other, "push", "-q", "origin", "HEAD:refs/heads/main")
	return sha
}

type res struct {
	code int
	out  string
	err  string
}

func (f *fx) znIn(dir string, args ...string) res {
	f.t.Helper()
	cmd := exec.Command(filepath.Join(f.main, "zn"), args...)
	cmd.Dir = dir
	cmd.Env = f.env
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("run zn %v: %v", args, err)
		}
	}
	return res{code: code, out: out.String(), err: errb.String()}
}

func (f *fx) zn(args ...string) res { return f.znIn(f.main, args...) }

func (f *fx) stateDir(id string) string { return filepath.Join(f.main, ".cache", "dispatch", id) }

func (f *fx) exDir(id string) string { return filepath.Join(f.stateDir(id), "exchange") }

func (f *fx) sha256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (f *fx) seedSealed(id string, files map[string]string) {
	f.t.Helper()
	dir := f.exDir(id)
	f.mkdir(dir)
	sealed := map[string]string{}
	for name, body := range files {
		f.write(filepath.Join(dir, name), body)
		sealed[name] = f.sha256(body)
	}
	stPath := filepath.Join(f.stateDir(id), "state.json")
	st := map[string]any{
		"dir":     f.stateDir(id),
		"history": []any{map[string]any{"cli": "claude", "detail": "done", "minutes": 0, "model": "claude-heavy-high", "outcome": "ok", "runtime": "claude-cli", "step": "z-design", "tokens": 100}},
		"id":      id,
		"merged":  map[string]any{},
		"mode":    "step",
		"outcome": "ok",
		"pending": map[string]any{},
		"pushed":  map[string]any{},
		"sealed":  sealed,
		"step":    "z-design",
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(stPath, string(raw)+"\n")
}

func (f *fx) readState(id string) map[string]any {
	raw := f.read(filepath.Join(f.stateDir(id), "state.json"))
	if raw == "" {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		f.t.Fatalf("parse state.json for %s: %v\n%s", id, err, raw)
	}
	return m
}

func (f *fx) callText(n int) string {
	return f.read(filepath.Join(f.fake, fmt.Sprintf("call-%d.txt", n)))
}

func (f *fx) promptOf(n int) string {
	text := f.callText(n)
	i := strings.Index(text, "prompt<<EOF\n")
	if i < 0 {
		return ""
	}
	rest := text[i+len("prompt<<EOF\n"):]
	j := strings.LastIndex(rest, "\nEOF\n")
	if j < 0 {
		return rest
	}
	return rest[:j]
}

func (f *fx) wantCode(got res, want int, contains ...string) {
	f.t.Helper()
	if got.code != want {
		f.t.Errorf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", got.code, want, got.out, got.err)
	}
	all := got.out + "\n" + got.err
	for _, w := range contains {
		if !strings.Contains(all, w) {
			f.t.Errorf("output missing %q:\n%s", w, all)
		}
	}
}

func TestAC1_ExchangeFormatAndIntegrity(t *testing.T) {
	t.Parallel()
	const okDate = "date: 2026-12-26T00:00:00Z\n"
	const qHead = okDate + "step: z-design\n\n"
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"stray filename", map[string]string{"001-ask.md": okDate + "\nreq", "notes.md": "x"}, "notes.md"},
		{"gap in numbering", map[string]string{"001-ask.md": okDate + "\nreq", "003-question.md": qHead + "q?"}, "003-question.md"},
		{"broken alternation two questions", map[string]string{"001-question.md": qHead + "q1", "002-question.md": qHead + "q2"}, "002-question.md"},
		{"answer first", map[string]string{"001-answer.md": okDate + "\nyes"}, "001-answer.md"},
		{"ask not first", map[string]string{"001-question.md": qHead + "q", "002-ask.md": okDate + "\nreq"}, "002-ask.md"},
		{"bad date", map[string]string{"001-question.md": "date: yesterday\nstep: z-design\n\nq"}, "001-question.md"},
		{"question missing step", map[string]string{"001-question.md": okDate + "\nq"}, "001-question.md"},
		{"ask with step", map[string]string{"001-ask.md": okDate + "step: z-design\n\nreq"}, "001-ask.md"},
	}
	for _, tc := range cases {
		f := newFX(t)
		f.seedSealed("c0010", tc.files)
		got := f.zn("dispatch", "retry", "c0010", "--cli", "claude")
		if got.code == 0 || !strings.Contains(got.out+got.err, tc.want) {
			t.Errorf("%s: got exit %d (%s%s), want refusal naming %q", tc.name, got.code, got.out, got.err, tc.want)
		}
	}

	// Dotfiles are ignored and exact message bytes (including trailing spaces) are preserved.
	f := newFX(t)
	exactBody := "## Q1\nKeep trailing spaces   \n\n"
	f.seedSealed("c0010", map[string]string{".ignore": "ok", "001-question.md": qHead + exactBody})
	f.write(filepath.Join(f.stateDir("c0010"), "questions.md"), exactBody)
	got := f.zn("dispatch", "retry", "c0010", "--answer", "yes  \n", "--cli", "claude")
	f.wantCode(got, 0)
	ans := f.read(filepath.Join(f.exDir("c0010"), "002-answer.md"))
	if !strings.HasSuffix(ans, "\n\nyes  \n") {
		t.Errorf("answer bytes altered: %q", ans)
	}

	// 999-message cap refuses a 1000th message (on capture z-ticket path; item steps refuse questions.md per c0321).
	fCap := newFX(t)
	many := make(map[string]string, 999)
	many["001-ask.md"] = okDate + "\nask"
	for i := 2; i <= 998; i += 2 {
		many[fmt.Sprintf("%03d-question.md", i)] = okDate + "step: z-ticket\n\nq"
		many[fmt.Sprintf("%03d-answer.md", i+1)] = okDate + "\na"
	}
	fCap.seedSealed("new", many)
	stCap := fCap.readState("new")
	stCap["step"] = "z-ticket"
	rawCap, _ := json.MarshalIndent(stCap, "", "  ")
	fCap.write(filepath.Join(fCap.stateDir("new"), "state.json"), string(rawCap)+"\n")
	fCap.write(filepath.Join(fCap.fake, "step.sh"), "printf '## Q999\\nMore?\\n' > \"$ZN_DISPATCH_DIR/questions.md\"\n")
	resCap := fCap.zn("dispatch", "retry", "new", "--cli", "claude")
	if resCap.code != 1 || !strings.Contains(resCap.out+resCap.err, "999") {
		t.Errorf("999 cap: got exit %d (%s%s), want exit 1 naming 999", resCap.code, resCap.out, resCap.err)
	}

	// Seal notices changed, added, and removed files.
	fSeal := newFX(t)
	fSeal.seedSealed("c0010", map[string]string{"001-question.md": qHead + "q"})
	fSeal.write(filepath.Join(fSeal.exDir("c0010"), "001-question.md"), qHead+"TAMPERED")
	fSeal.wantCode(fSeal.zn("dispatch", "retry", "c0010", "--cli", "claude"), 1, "changed", "001-question.md")
	fSeal.write(filepath.Join(fSeal.exDir("c0010"), "001-question.md"), qHead+"q")
	fSeal.write(filepath.Join(fSeal.exDir("c0010"), "002-answer.md"), okDate+"\nplanted")
	fSeal.wantCode(fSeal.zn("dispatch", "retry", "c0010", "--cli", "claude"), 1, "added", "002-answer.md")
	_ = os.Remove(filepath.Join(fSeal.exDir("c0010"), "002-answer.md"))
	_ = os.Remove(filepath.Join(fSeal.exDir("c0010"), "001-question.md"))
	fSeal.wantCode(fSeal.zn("dispatch", "retry", "c0010", "--cli", "claude"), 1, "removed", "001-question.md")

	// 64 KiB answer accepted at exact limit, refused at +1, blank, or NUL.
	limit := 64 * 1024
	fLim := newFX(t)
	fLim.seedSealed("c0010", map[string]string{"001-question.md": qHead + "q"})
	fLim.write(filepath.Join(fLim.stateDir("c0010"), "questions.md"), "q")
	fLim.write(filepath.Join(fLim.base, "over.txt"), strings.Repeat("a", limit+1))
	fLim.write(filepath.Join(fLim.base, "nul.txt"), "hi\x00there")
	fLim.write(filepath.Join(fLim.base, "exact.txt"), strings.Repeat("b", limit))
	if r := fLim.zn("dispatch", "retry", "c0010", "--answer-file", filepath.Join(fLim.base, "over.txt"), "--cli", "claude"); r.code == 0 {
		t.Errorf("oversized answer accepted")
	}
	if r := fLim.zn("dispatch", "retry", "c0010", "--answer-file", filepath.Join(fLim.base, "nul.txt"), "--cli", "claude"); r.code == 0 {
		t.Errorf("binary answer accepted")
	}
	if r := fLim.zn("dispatch", "retry", "c0010", "--answer", "   \n", "--cli", "claude"); r.code == 0 {
		t.Errorf("blank answer accepted")
	}
	fLim.wantCode(fLim.zn("dispatch", "retry", "c0010", "--answer-file", filepath.Join(fLim.base, "exact.txt"), "--cli", "claude"), 0)
}

func TestAC2_PromptExchangeForms(t *testing.T) {
	t.Parallel()
	const okDate = "date: 2026-12-26T00:00:00Z\n"
	const qHead = okDate + "step: z-design\n\n"

	// 1. First run with no exchange has no exchange paragraph.
	f0 := newFX(t)
	f0.wantCode(f0.zn("dispatch", "z-design", "c0010", "--cli", "claude"), 0)
	p0 := f0.promptOf(1)
	if strings.Contains(p0, "exchange/") {
		t.Errorf("empty-exchange prompt unexpectedly mentions exchange/:\n%s", p0)
	}

	// 2. Ask-only exchange names 001-ask.md as the user's own request.
	f1 := newFX(t)
	f1.seedSealed("c0010", map[string]string{"001-ask.md": okDate + "\nfix the widget"})
	f1.wantCode(f1.zn("dispatch", "z-design", "c0010", "--cli", "claude"), 0)
	p1 := f1.promptOf(1)
	if !strings.Contains(p1, "001-ask.md") || !strings.Contains(strings.ToLower(p1), "no step has asked") {
		t.Errorf("ask-only prompt missing expected guidance:\n%s", p1)
	}

	// 3. Re-run of asker with normal answer and with no-reply.
	f2 := newFX(t)
	f2.seedSealed("c0010", map[string]string{"001-ask.md": okDate + "\nask", "002-question.md": qHead + "q?"})
	f2.write(filepath.Join(f2.stateDir("c0010"), "questions.md"), "q?")
	f2.wantCode(f2.zn("dispatch", "retry", "c0010", "--answer", "option A", "--cli", "claude"), 0)
	p2 := f2.promptOf(1)
	for _, want := range []string{"001-ask.md", "002-question.md", "003-answer.md", "re-run"} {
		if !strings.Contains(p2, want) {
			t.Errorf("re-run prompt missing %q:\n%s", want, p2)
		}
	}

	f3 := newFX(t)
	f3.seedSealed("c0010", map[string]string{"001-question.md": qHead + "q?"})
	f3.write(filepath.Join(f3.stateDir("c0010"), "questions.md"), "q?")
	f3.wantCode(f3.zn("dispatch", "retry", "c0010", "--cli", "claude"), 0)
	p3 := f3.promptOf(1)
	if !strings.Contains(strings.ToLower(p3), "no reply") && !strings.Contains(strings.ToLower(p3), "unanswered") {
		t.Errorf("no-reply prompt missing unanswered guidance:\n%s", p3)
	}

	// 4. Different step after z-ticket's exchange is told earlier steps exchanged messages, not re-run.
	f4 := newFX(t)
	f4.seedSealed("c0010", map[string]string{
		"001-ask.md":      okDate + "\nask",
		"002-question.md": okDate + "step: z-ticket\n\nrestate?",
		"003-answer.md":   okDate + "\napproved",
	})
	f4.wantCode(f4.zn("dispatch", "z-design", "c0010", "--cli", "claude"), 0)
	p4 := f4.promptOf(1)
	if !strings.Contains(strings.ToLower(p4), "not yours") {
		t.Errorf("other-step prompt should warn earlier answers are not yours:\n%s", p4)
	}
}

func TestAC3_RetryAnswersAndSafety(t *testing.T) {
	t.Parallel()
	// Item step writing questions.md is refused (c0321); capture step stops with questions.md and retry --answer passes answer.
	fItem := newFX(t)
	fItem.write(filepath.Join(fItem.fake, "step-1.sh"), "printf '## Q1\\nWhich option?\\n' > \"$ZN_DISPATCH_DIR/questions.md\"\n")
	fItem.wantCode(fItem.zn("dispatch", "z-design", "c0010", "--cli", "claude"), 1, "escalation.md", "zn block")

	f := newFX(t)
	f.write(filepath.Join(f.fake, "step-1.sh"), "printf '## Q1\\nWhich option?\\n' > \"$ZN_DISPATCH_DIR/questions.md\"\n")
	f.wantCode(f.zn("dispatch", "new", "capture question", "--cli", "claude"), 3, "questions.md", "zn dispatch retry new")
	qCopy := f.read(filepath.Join(f.exDir("new"), "002-question.md"))
	if !strings.Contains(qCopy, "step: z-ticket") || !strings.Contains(qCopy, "## Q1") {
		t.Fatalf("002-question.md missing step or body: %q", qCopy)
	}

	// Refused flags leave exchange untouched.
	f.write(filepath.Join(f.base, "ans.txt"), "from file")
	if r := f.zn("dispatch", "retry", "new", "--answer", "inline", "--answer-file", filepath.Join(f.base, "ans.txt"), "--cli", "claude"); r.code == 0 {
		t.Errorf("both flags should be refused")
	}
	// Edited questions.md with --answer is refused.
	qPath := filepath.Join(f.stateDir("new"), "questions.md")
	f.write(qPath, "## Q1\nWhich option?\nAnswer: edited\n")
	if r := f.zn("dispatch", "retry", "new", "--answer", "flag", "--cli", "claude"); r.code == 0 {
		t.Errorf("edit + flag should be refused")
	}
	// Relative --answer-file from outside checkout resolves relative to caller dir.
	f.write(qPath, "## Q1\nWhich option?\n")
	outside := filepath.Join(f.base, "outside")
	f.mkdir(outside)
	f.write(filepath.Join(outside, "reply.txt"), "outside reply")
	f.wantCode(f.znIn(outside, "dispatch", "retry", "new", "--answer-file", "reply.txt", "--cli", "claude"), 1, "z-ticket ended failed")
	if !strings.Contains(f.callText(2), "outside reply") {
		t.Errorf("re-run step did not see relative outside --answer-file:\n%s", f.callText(2))
	}
	if !f.exists(filepath.Join(f.stateDir("new"), "answered-1.md")) || f.exists(qPath) {
		t.Errorf("questions.md was not moved to answered-1.md")
	}

	// Answer with no waiting question is refused.
	if r := f.zn("dispatch", "retry", "new", "--answer", "late", "--cli", "claude"); r.code == 0 {
		t.Errorf("answer with no waiting question should be refused")
	}

	// Symlink in exchange is refused; --forget-exchange sets it aside without deleting.
	fLink := newFX(t)
	fLink.mkdir(fLink.exDir("c0010"))
	fLink.write(filepath.Join(fLink.stateDir("c0010"), "state.json"), fmt.Sprintf(`{"dir":%q,"history":{},"id":"c0010","merged":{},"mode":"step","outcome":"failed","pending":{},"pushed":{},"step":"z-design"}`+"\n", fLink.stateDir("c0010")))
	target := filepath.Join(fLink.base, "secret.txt")
	fLink.write(target, "secret")
	if err := os.Symlink(target, filepath.Join(fLink.exDir("c0010"), "001-ask.md")); err != nil {
		t.Fatal(err)
	}
	if r := fLink.zn("dispatch", "retry", "c0010", "--cli", "claude"); r.code == 0 || !strings.Contains(r.out+r.err, "--forget-exchange") {
		t.Errorf("symlink exchange should refuse naming --forget-exchange, got %d (%s%s)", r.code, r.out, r.err)
	}
	fLink.wantCode(fLink.zn("dispatch", "retry", "c0010", "--forget-exchange", "--cli", "claude"), 0)
	entries, _ := os.ReadDir(fLink.stateDir("c0010"))
	foundAside := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "exchange-forgotten-") {
			foundAside = true
		}
	}
	if !foundAside {
		t.Errorf("--forget-exchange did not preserve exchange-forgotten-* folder")
	}

	// Recorded half-state (answering) completes the rename without adding a second answer.
	fHalf := newFX(t)
	const okDate = "date: 2026-12-26T00:00:00Z\n"
	qBody := "## Q1\nWhich?\n"
	fHalf.seedSealed("c0010", map[string]string{
		"001-question.md": okDate + "step: z-design\n\n" + qBody,
		"002-answer.md":   okDate + "\nalready saved",
	})
	fHalf.write(filepath.Join(fHalf.stateDir("c0010"), "questions.md"), qBody)
	st := fHalf.readState("c0010")
	st["answering"] = fHalf.sha256(qBody)
	raw, _ := json.MarshalIndent(st, "", "  ")
	fHalf.write(filepath.Join(fHalf.stateDir("c0010"), "state.json"), string(raw)+"\n")
	if r := fHalf.zn("dispatch", "retry", "c0010", "--answer", "second", "--cli", "claude"); r.code == 0 {
		t.Errorf("second answer during answering half-state should be refused")
	}
	fHalf.wantCode(fHalf.zn("dispatch", "retry", "c0010", "--cli", "claude"), 0)
	exFiles, _ := os.ReadDir(fHalf.exDir("c0010"))
	if len(exFiles) != 2 {
		t.Errorf("half-state recovery added extra exchange files: %d", len(exFiles))
	}

	// Withdrawn question: user deleted questions.md; next step records withdrawn answer before starting.
	fW := newFX(t)
	fW.seedSealed("c0010", map[string]string{"001-question.md": okDate + "step: z-design\n\nold q?"})
	fW.wantCode(fW.zn("dispatch", "z-design", "c0010", "--cli", "claude"), 0)
	withdrawn := fW.read(filepath.Join(fW.exDir("c0010"), "002-answer.md"))
	if !strings.Contains(strings.ToLower(withdrawn), "removed") && !strings.Contains(strings.ToLower(withdrawn), "no reply") {
		t.Errorf("expected withdrawn answer in 002-answer.md, got %q", withdrawn)
	}
}

func TestAC4_AnyStepAndNestedStop(t *testing.T) {
	t.Parallel()
	// By-hand step while a pre-existing question waits starts nothing.
	f := newFX(t)
	f.mkdir(f.stateDir("c0010"))
	f.write(filepath.Join(f.stateDir("c0010"), "questions.md"), "## Q1\nStop?\n")
	f.wantCode(f.zn("dispatch", "z-design", "c0010", "--cli", "claude"), 3, "retry c0010")
	if f.callText(1) != "" {
		t.Errorf("by-hand step started while questions.md waited")
	}

	// Nested review step stopping with questions tells author to ask, and re-dispatched review sees parent exchange.
	fNest := newFX(t)
	const okDate = "date: 2026-12-26T00:00:00Z\n"
	fNest.seedSealed("c0010", map[string]string{
		"001-ask.md":      okDate + "\nparent ask",
		"002-question.md": okDate + "step: z-design\n\nparent q?",
		"003-answer.md":   okDate + "\nparent answer",
	})
	// Run a nested step via ZN_DISPATCH_DIR inside a worktree.
	wt := filepath.Join(fNest.main, ".worktree", "prep-c0010")
	fNest.git(fNest.main, "worktree", "add", "-q", "-b", "prep-c0010", wt, "origin/main")
	fNest.write(filepath.Join(fNest.fake, "step-1.sh"), "printf '## Q1\\nReviewer asks?\\n' > \"$ZN_DISPATCH_DIR/questions.md\"\n")
	fNest.env = append(fNest.env, "ZN_DISPATCH_DIR="+fNest.stateDir("c0010"))
	r := fNest.znIn(wt, "dispatch", "zz-review", "c0010", "--mode", "design", "--cli", "claude")
	fNest.wantCode(r, 3, "questions.md")
	if !strings.Contains(fNest.promptOf(1), "003-answer.md") || !strings.Contains(strings.ToLower(fNest.promptOf(1)), "only read") {
		t.Errorf("nested step prompt did not expose parent exchange read-only:\n%s", fNest.promptOf(1))
	}
}

func TestAC5_CaptureLifecycleAndAdoption(t *testing.T) {
	t.Parallel()
	// Dry run records nothing.
	fDry := newFX(t)
	fDry.wantCode(fDry.zn("dispatch", "new", "dry capture words", "--dry-run", "--cli", "claude"), 0)
	if fDry.exists(filepath.Join(fDry.exDir("new"), "001-ask.md")) {
		t.Fatalf("dry run wrote 001-ask.md")
	}

	// Capture asks, keeps words dated, refuses new words while waiting, retries by name, and moves exchange to new issue.
	f := newFX(t)
	f.write(filepath.Join(f.fake, "step-1.sh"), "printf '## Q1\\nConfirm restatement?\\n' > \"$ZN_DISPATCH_DIR/questions.md\"\n")
	got := f.zn("dispatch", "new", "build a frog counter", "--cli", "claude")
	f.wantCode(got, 3, "retry new")
	if strings.Contains(got.out+got.err, "made 0 issues") {
		t.Errorf("capture question stop misreported as made 0 issues: %s%s", got.out, got.err)
	}
	ask := f.read(filepath.Join(f.exDir("new"), "001-ask.md"))
	if !strings.Contains(ask, "date: ") || !strings.Contains(ask, "build a frog counter") {
		t.Fatalf("001-ask.md missing date or words: %q", ask)
	}
	// New words refused while capture waits.
	if r := f.zn("dispatch", "new", "overwrite attempt", "--cli", "claude"); r.code == 0 {
		t.Errorf("new words accepted while capture waits")
	}
	// --forget-exchange + --answer on new refused before moving anything.
	if r := f.zn("dispatch", "retry", "new", "--forget-exchange", "--answer", "hi", "--cli", "claude"); r.code == 0 {
		t.Errorf("--forget-exchange with --answer on new should be refused")
	}
	if !f.exists(filepath.Join(f.exDir("new"), "001-ask.md")) {
		t.Errorf("refused --forget-exchange moved 001-ask.md")
	}

	// Legacy c0117-era capture (waiting questions.md, no ask) is cleared by retry new and refuses --answer.
	fLeg := newFX(t)
	fLeg.mkdir(fLeg.stateDir("new"))
	fLeg.write(filepath.Join(fLeg.stateDir("new"), "questions.md"), "## Q1\nOld?\n")
	if r := fLeg.zn("dispatch", "retry", "new", "--answer", "no", "--cli", "claude"); r.code == 0 {
		t.Errorf("legacy retry new accepted --answer")
	}
	fLeg.wantCode(fLeg.zn("dispatch", "retry", "new", "--cli", "claude"), 0, "dispatch new")
	if fLeg.exists(filepath.Join(fLeg.stateDir("new"), "questions.md")) {
		t.Errorf("legacy retry new left questions.md waiting")
	}

	// Capture whose push intent landed c0030 is adopted by retry new (unrelated issue ignored) and joins target exchange.
	fAdopt := newFX(t)
	const okDate = "date: 2026-12-26T00:00:00Z\n"
	baseSHA := fAdopt.git(fAdopt.main, "rev-parse", "origin/main")
	c30SHA := fAdopt.pushOther("new c0030", map[string]string{
		fxItems + "c0030/c0030.md": fxIssueDoc("c0030", "new-amber-walrus-copper", "draft"),
		fxItems + "c0030/check.sh": fxCheckText,
	})
	// Unrelated issue from another session must not confuse adoption.
	fAdopt.pushOther("other c0031", map[string]string{
		fxItems + "c0031/c0031.md": fxIssueDoc("c0031", "new-amber-walrus-copper", "draft"),
		fxItems + "c0031/check.sh": fxCheckText,
	})
	fAdopt.seedSealed("new", map[string]string{"001-ask.md": okDate + "\ncapture words"})
	stNew := fAdopt.readState("new")
	stNew["pushes"] = []map[string]string{{"base": baseSHA, "sha": c30SHA}}
	stNew["outcome"] = "failed"
	stNew["step"] = "z-ticket"
	rawNew, _ := json.MarshalIndent(stNew, "", "  ")
	fAdopt.write(filepath.Join(fAdopt.stateDir("new"), "state.json"), string(rawNew)+"\n")
	fAdopt.write(filepath.Join(fAdopt.stateDir("new"), "questions.md"), "## Q1\nLeftover?\n")
	fAdopt.seedSealed("c0030", map[string]string{"001-question.md": okDate + "step: z-design\n\nissue q?"})
	fAdopt.write(filepath.Join(fAdopt.stateDir("c0030"), "questions.md"), "issue q?")

	fAdopt.wantCode(fAdopt.zn("dispatch", "retry", "new", "--cli", "claude"), 0, "c0030")
	entries, _ := os.ReadDir(fAdopt.exDir("c0030"))
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	if strings.Join(names, ",") != "001-ask.md,002-question.md" {
		t.Errorf("joined exchange = %v, want [001-ask.md 002-question.md]", names)
	}
	if !strings.Contains(fAdopt.read(filepath.Join(fAdopt.exDir("c0030"), "002-question.md")), "step: z-design") {
		t.Errorf("joined question lost step header")
	}
	if fAdopt.exists(filepath.Join(fAdopt.stateDir("new"), "questions.md")) {
		t.Errorf("adoption left slot questions.md waiting")
	}
	if !fAdopt.exists(filepath.Join(fAdopt.stateDir("c0030"), "questions.md")) {
		t.Errorf("adoption clobbered target issue questions.md")
	}
}

func TestAC6_MultiRoundExchangeAppends(t *testing.T) {
	t.Parallel()
	f := newFX(t)
	f.write(filepath.Join(f.fake, "step-1.sh"), "printf '## Q1\\nFirst?\\n' > \"$ZN_DISPATCH_DIR/questions.md\"\n")
	f.write(filepath.Join(f.fake, "step-2.sh"), "printf '## Q2\\nSecond?\\n' > \"$ZN_DISPATCH_DIR/questions.md\"\n")
	f.wantCode(f.zn("dispatch", "new", "multi round capture", "--cli", "claude"), 3)
	m1 := f.read(filepath.Join(f.exDir("new"), "001-ask.md"))
	m2 := f.read(filepath.Join(f.exDir("new"), "002-question.md"))
	f.wantCode(f.zn("dispatch", "retry", "new", "--answer", "first reply", "--cli", "claude"), 3)
	m3 := f.read(filepath.Join(f.exDir("new"), "003-answer.md"))
	m4 := f.read(filepath.Join(f.exDir("new"), "004-question.md"))
	f.wantCode(f.zn("dispatch", "retry", "new", "--answer", "second reply", "--cli", "claude"), 1, "z-ticket ended failed")

	if f.read(filepath.Join(f.exDir("new"), "001-ask.md")) != m1 ||
		f.read(filepath.Join(f.exDir("new"), "002-question.md")) != m2 ||
		f.read(filepath.Join(f.exDir("new"), "003-answer.md")) != m3 ||
		f.read(filepath.Join(f.exDir("new"), "004-question.md")) != m4 {
		t.Errorf("earlier messages changed across rounds")
	}
	p3 := f.promptOf(3)
	for _, want := range []string{"001-ask.md", "002-question.md", "003-answer.md", "004-question.md", "005-answer.md"} {
		if !strings.Contains(p3, want) {
			t.Errorf("round 3 prompt missing %q:\n%s", want, p3)
		}
	}
}

func TestAC8_QuotaFallbackStopsAfterAction(t *testing.T) {
	t.Parallel()
	// A z-ticket attempt that leaves questions.md and hits quota must not run the fallback CLI.
	f := newFX(t)
	f.write(filepath.Join(f.fake, "step-1.sh"), "printf '## Q1\\nConfirm?\\n' > \"$ZN_DISPATCH_DIR/questions.md\"\n")
	f.write(filepath.Join(f.fake, "mode-1"), "quota")
	r := f.zn("dispatch", "new", "quota after ask", "--cli", "claude")
	// Either exit 3 (question stop) or exit 1 (quota), never calling grok!
	if r.code != 3 && r.code != 1 {
		t.Errorf("unexpected exit %d: %s%s", r.code, r.out, r.err)
	}
	order := strings.TrimSpace(f.read(filepath.Join(f.fake, "cli-order.txt")))
	if order != "claude" {
		t.Errorf("fallback ran after questions.md was written: cli-order=%q, want %q", order, "claude")
	}
}
