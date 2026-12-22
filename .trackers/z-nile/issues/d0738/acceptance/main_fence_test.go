package d0738_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	builtZn   string
	buildErr  error
	buildDir  string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("D0738_TOP"); top != "" {
		if phys, err := filepath.EvalSymlinks(top); err == nil {
			return phys
		}
		return top
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	s := strings.TrimSpace(string(out))
	if phys, err := filepath.EvalSymlinks(s); err == nil {
		return phys
	}
	return s
}

func znBinary(t *testing.T) string {
	t.Helper()
	if pre := os.Getenv("D0738_ZN_BIN"); pre != "" {
		return pre
	}
	buildOnce.Do(func() {
		top := os.Getenv("D0738_TOP")
		if top == "" {
			if out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output(); err == nil {
				top = strings.TrimSpace(string(out))
			}
		}
		base := os.Getenv("TMPDIR")
		if base == "" {
			base = os.TempDir()
		}
		dir, err := os.MkdirTemp(base, "d0738-zn-*")
		if err != nil {
			buildErr = err
			return
		}
		buildDir = dir
		bin := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
		cmd.Dir = filepath.Join(top, "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = &cmdErr{msg: "go build ./cmd/zn failed: " + string(out), err: err}
			return
		}
		builtZn = bin
	})
	if buildErr != nil {
		t.Fatalf("build zn: %v", buildErr)
	}
	return builtZn
}

type cmdErr struct {
	msg string
	err error
}

func (e *cmdErr) Error() string { return e.msg + ": " + e.err.Error() }

func physDir(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatalf("abs %s: %v", p, err)
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

func realGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" && !strings.Contains(g, "z-nile/bin") {
		return g
	}
	pathEnv := os.Getenv("PATH")
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" || strings.Contains(dir, "z-nile/bin") {
			continue
		}
		cand := filepath.Join(dir, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatalf("could not locate real git outside z-nile/bin on PATH=%q", pathEnv)
	return ""
}

func stripWrapperBins(pathEnv string) string {
	var out []string
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" || strings.Contains(dir, "z-nile/bin") {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func cleanEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	home := physDir(t, t.TempDir())
	xdg := filepath.Join(home, ".config")
	if err := os.MkdirAll(xdg, 0o755); err != nil {
		t.Fatalf("mkdir xdg: %v", err)
	}
	globalCfg := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(globalCfg, []byte("[gc]\n\tauto = 0\n[maintenance]\n\tauto = false\n"), 0o644); err != nil {
		t.Fatalf("write gitconfig: %v", err)
	}
	dropPrefixes := []string{
		"ZN_",
		"HOME=",
		"XDG_CONFIG_HOME=",
		"GIT_DIR=",
		"GIT_WORK_TREE=",
		"GIT_COMMON_DIR=",
		"GIT_INDEX_FILE=",
		"GIT_OBJECT_DIRECTORY=",
		"GIT_CONFIG_GLOBAL=",
		"GIT_CONFIG_SYSTEM=",
		"GIT_CONFIG_NOSYSTEM=",
		"GIT_CONFIG_COUNT=",
		"GIT_CONFIG_KEY_",
		"GIT_CONFIG_VALUE_",
		"CLAUDE_CODE_SESSION_ID=",
		"GROK_SESSION_ID=",
		"KIMI_SESSION_ID=",
		"KIMI_CODE_SESSION_ID=",
		"ANTIGRAVITY_",
		"CURSOR_AGENT=",
		"CLAUDECODE=",
		"AI_AGENT=",
	}
	var out []string
	for _, kv := range os.Environ() {
		skip := false
		for _, p := range dropPrefixes {
			if strings.HasPrefix(kv, p) {
				skip = true
				break
			}
		}
		if !skip {
			out = append(out, kv)
		}
	}
	out = append(out,
		"HOME="+home,
		"XDG_CONFIG_HOME="+xdg,
		"GIT_CONFIG_GLOBAL="+globalCfg,
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"ZN_LIVE=off",
		"GIT_AUTHOR_NAME=tester",
		"GIT_AUTHOR_EMAIL=tester@example.invalid",
		"GIT_COMMITTER_NAME=tester",
		"GIT_COMMITTER_EMAIL=tester@example.invalid",
	)
	return append(out, extra...)
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func runGit(t *testing.T, gitBin, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func makeRepoWithWorktree(t *testing.T) (mainDir, wtDir, stageDir, gitBin string, baseEnv []string) {
	t.Helper()
	base := physDir(t, t.TempDir())
	gitBin = realGit(t)
	baseEnv = cleanEnv(t)
	origin := filepath.Join(base, "origin.git")
	mainDir = filepath.Join(base, "main")
	wtDir = filepath.Join(mainDir, ".worktree", "R0010")
	stageDir = filepath.Join(mainDir, ".cache", "plumbing", "d0738")

	runGit(t, gitBin, base, baseEnv, "init", "--bare", "-q", "-b", "main", origin)
	runGit(t, gitBin, base, baseEnv, "init", "-q", "-b", "main", mainDir)
	writeFile(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.worktree/\n/.trackers/*/rafts/active/*/prompt.md\nzn\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n", 0o644)
	writeFile(t, filepath.Join(mainDir, ".trackers", "next"), "issue 20 alpha-beta\nraft 20 alpha-beta\n", 0o644)
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "active", "c0010", "c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: Sample\nslug: sample\nraft: R0010\ndesign: ready\nstatus: active-a-b-c\n---\n\n# c0010\n", 0o644)
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "rafts", "active", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: chore\ntitle: Sample raft\nslug: sample-raft\nissues: [c0010]\ndesign: ready\nstatus: active-a-b-c\n---\n\n# R0010\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "README.md"), "original\n", 0o644)
	runGit(t, gitBin, mainDir, baseEnv, "add", "-A")
	runGit(t, gitBin, mainDir, baseEnv, "commit", "-q", "-m", "seed")
	runGit(t, gitBin, mainDir, baseEnv, "remote", "add", "origin", origin)
	runGit(t, gitBin, mainDir, baseEnv, "push", "-q", "origin", "main")
	runGit(t, gitBin, mainDir, baseEnv, "worktree", "add", "-q", "-b", "R0010/1/c0010", wtDir, "origin/main")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatalf("mkdir stage: %v", err)
	}
	return mainDir, wtDir, stageDir, gitBin, baseEnv
}

func runCmd(t *testing.T, bin string, args []string, cwd string, env []string, stdin string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = cwd
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return code, out.String(), errb.String()
}

// TestD0738AC1_ZRunPromptUsesDispatchCache verifies that dispatched z-run copies the readied prompt
// under .cache/dispatch/<id>/prompt.md and passes that path — never a main-checkout .trackers/.../prompt.md path.
func TestD0738AC1_ZRunPromptUsesDispatchCache(t *testing.T) {
	zn := znBinary(t)
	mainDir, _, _, gitBin, baseEnv := makeRepoWithWorktree(t)

	const modelsTOML = `[dispatch]
auto_merge = []
stall_seconds = 60
tool_seconds = 60
[clis.claude]
light = { model = "claude-light", effort = "medium" }
heavy = { model = "claude-heavy", effort = "high" }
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
`
	writeFile(t, filepath.Join(mainDir, ".models.toml"), modelsTOML, 0o644)
	runGit(t, gitBin, mainDir, baseEnv, "add", ".models.toml")
	runGit(t, gitBin, mainDir, baseEnv, "commit", "-q", "-m", "add models")
	runGit(t, gitBin, mainDir, baseEnv, "push", "-q", "origin", "main")

	const sentinel = "# Raft R0010 prompt sentinel\nFollow zz-execute.\n"
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "rafts", "active", "R0010", "prompt.md"), sentinel, 0o644)
	writeFile(t, filepath.Join(mainDir, "zn"), "#!/bin/sh\nexec \""+zn+"\" \"$@\"\n", 0o755)
	capturedFile := filepath.Join(mainDir, ".cache", "captured-prompt.txt")
	fakeClaude := `#!/bin/sh
prev=""
for a in "$@"; do
  if [ "$prev" = "-p" ]; then
    printf '%s' "$a" > "` + capturedFile + `"
    break
  fi
  prev="$a"
done
printf '{"type":"result","subtype":"success","is_error":false,"result":"done","usage":{"input_tokens":10,"output_tokens":5}}\n'
`
	writeFile(t, filepath.Join(mainDir, ".cache", "bin", "claude"), fakeClaude, 0o755)
	tokenFile := filepath.Join(mainDir, ".cache", "token")
	writeFile(t, tokenFile, "dummy-token\n", 0o600)

	origPath := stripWrapperBins(os.Getenv("PATH"))
	env := append(append([]string{}, baseEnv...),
		"PATH="+filepath.Join(mainDir, ".cache", "bin")+string(os.PathListSeparator)+origPath,
		"ZN_AGENT_TOKEN_FILE="+tokenFile,
		"ZN_REAL_GIT="+gitBin,
	)
	code, stdout, stderr := runCmd(t, zn, []string{"dispatch", "z-run", "R0010", "--cli", "claude"}, mainDir, env, "")
	if code != 0 {
		t.Fatalf("zn dispatch z-run exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	rawPrompt, err := os.ReadFile(capturedFile)
	if err != nil {
		t.Fatalf("fake claude did not capture prompt: %v", err)
	}
	prompt := string(rawPrompt)
	wantCachePrompt := filepath.Join(mainDir, ".cache", "dispatch", "R0010", "prompt.md")
	if strings.Contains(prompt, filepath.Join(".trackers", "z-nile", "rafts", "active", "R0010", "prompt.md")) {
		t.Fatalf("z-run prompt leaked main-checkout .trackers/.../prompt.md path:\n%s", prompt)
	}
	if !strings.Contains(prompt, wantCachePrompt) {
		t.Fatalf("z-run prompt missing %s:\n%s", wantCachePrompt, prompt)
	}
	copied, err := os.ReadFile(wantCachePrompt)
	if err != nil {
		t.Fatalf("expected copied prompt at %s: %v", wantCachePrompt, err)
	}
	if string(copied) != sentinel {
		t.Fatalf("copied prompt mismatch: got %q, want %q", string(copied), sentinel)
	}
}

// TestD0738AC2_PreEditHookFencesMainCheckout verifies PreToolUse JSON wiring, executable pre-edit.sh handoff,
// and that zn hook pre-edit refuses edits/writes targeting the main checkout outside .cache/ while allowing
// the session's own worktree, .cache/, $ZN_STAGE_DIR, and non-worktree human main-checkout sessions.
func TestD0738AC2_PreEditHookFencesMainCheckout(t *testing.T) {
	top := repoRoot(t)
	zn := znBinary(t)
	mainDir, wtDir, stageDir, _, baseEnv := makeRepoWithWorktree(t)

	// Parse .agents/hooks.json and verify PreToolUse edit/write matcher wires scripts/hooks/pre-edit.sh.
	agentsRaw, err := os.ReadFile(filepath.Join(top, ".agents", "hooks.json"))
	if err != nil {
		t.Fatalf("read .agents/hooks.json: %v", err)
	}
	var agentsCfg map[string]struct {
		PreToolUse []struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"PreToolUse"`
	}
	if err := json.Unmarshal(agentsRaw, &agentsCfg); err != nil {
		t.Fatalf("parse .agents/hooks.json: %v", err)
	}
	foundAgents := false
	for _, group := range agentsCfg {
		for _, entry := range group.PreToolUse {
			if strings.Contains(entry.Matcher, "write_file") && strings.Contains(entry.Matcher, "edit_file") {
				for _, h := range entry.Hooks {
					if strings.Contains(h.Command, "scripts/hooks/pre-edit.sh") {
						foundAgents = true
					}
				}
			}
		}
	}
	if !foundAgents {
		t.Fatalf(".agents/hooks.json missing PreToolUse edit/write matcher wiring scripts/hooks/pre-edit.sh")
	}

	// Parse .claude/settings.json and verify hooks.PreToolUse Edit/Write matcher wires scripts/hooks/pre-edit.sh.
	claudeRaw, err := os.ReadFile(filepath.Join(top, ".claude", "settings.json"))
	if err != nil {
		t.Fatalf("read .claude/settings.json: %v", err)
	}
	var claudeCfg struct {
		Hooks struct {
			PreToolUse []struct {
				Matcher string `json:"matcher"`
				Hooks   []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(claudeRaw, &claudeCfg); err != nil {
		t.Fatalf("parse .claude/settings.json: %v", err)
	}
	foundClaude := false
	for _, entry := range claudeCfg.Hooks.PreToolUse {
		if strings.Contains(entry.Matcher, "Edit") && strings.Contains(entry.Matcher, "Write") {
			for _, h := range entry.Hooks {
				if strings.Contains(h.Command, "scripts/hooks/pre-edit.sh") {
					foundClaude = true
				}
			}
		}
	}
	if !foundClaude {
		t.Fatalf(".claude/settings.json missing hooks.PreToolUse Edit/Write matcher wiring scripts/hooks/pre-edit.sh")
	}

	hookScript := filepath.Join(top, "scripts", "hooks", "pre-edit.sh")
	st, err := os.Stat(hookScript)
	if err != nil {
		t.Fatalf("stat scripts/hooks/pre-edit.sh: %v", err)
	}
	if st.Mode()&0o111 == 0 {
		t.Fatalf("scripts/hooks/pre-edit.sh is not executable (mode %v)", st.Mode())
	}
	scriptRaw, err := os.ReadFile(hookScript)
	if err != nil {
		t.Fatalf("read scripts/hooks/pre-edit.sh: %v", err)
	}
	if !strings.Contains(string(scriptRaw), "hook pre-edit") {
		t.Fatalf("scripts/hooks/pre-edit.sh does not invoke hook pre-edit")
	}

	escapeLink := filepath.Join(mainDir, ".cache", "escape-link")
	if err := os.Symlink(filepath.Join(mainDir, ".trackers"), escapeLink); err != nil {
		t.Fatalf("symlink escape: %v", err)
	}

	claudePayload := func(tool, cwd, file string) string {
		key := "file_path"
		if tool == "NotebookEdit" {
			key = "notebook_path"
		}
		b, _ := json.Marshal(map[string]any{
			"tool_name":  tool,
			"cwd":        cwd,
			"tool_input": map[string]any{key: file},
		})
		return string(b)
	}
	agyPayload := func(cwd, file string) string {
		b, _ := json.Marshal(map[string]any{
			"hookEventName": "PreToolUse",
			"cwd":           cwd,
			"toolCall":      map[string]any{"args": map[string]any{"TargetFile": file}},
		})
		return string(b)
	}

	mainTracker := filepath.Join(mainDir, ".trackers", "z-nile", "issues", "active", "c0010", "c0010.md")
	wtTracker := filepath.Join(wtDir, ".trackers", "z-nile", "issues", "active", "c0010", "c0010.md")
	stageDoc := filepath.Join(stageDir, ".trackers", "z-nile", "issues", "d0738", "d0738.md")
	cacheNote := filepath.Join(mainDir, ".cache", "dispatch", "d0738", "notes.txt")
	escapedMain := filepath.Join(escapeLink, "z-nile", "issues", "active", "c0010", "c0010.md")

	// Realistic linked-worktree ZN_CHECKOUT points at wtDir (never assuming mainDir == ZN_CHECKOUT).
	wtEnv := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+wtDir)
	noCheckoutEnv := append([]string{}, baseEnv...)
	dispEnv := append(append([]string{}, baseEnv...),
		"ZN_CHECKOUT="+mainDir,
		"ZN_DISPATCH=1",
		"ZN_STAGE_DIR="+stageDir,
		"ZN_STAGE_ROOT="+mainDir,
	)

	// Refused: main checkout edits from worktree (with ZN_CHECKOUT=wtDir and unset), NotebookEdit, relative path,
	// dispatched staged session, symlink escape, and interactive worktree session whose cwd moved to mainDir.
	wtExportedWTEnv := append(append([]string{}, wtEnv...), "GIT_WORK_TREE="+mainDir)
	for _, tc := range []struct {
		name    string
		env     []string
		cwd     string
		payload string
		isAgy   bool
	}{
		{"claude worktree->main", wtEnv, wtDir, claudePayload("Edit", wtDir, mainTracker), false},
		{"claude worktree exported GIT_WORK_TREE->main", wtExportedWTEnv, wtDir, claudePayload("Edit", wtDir, mainTracker), false},
		{"claude worktree unset ZN_CHECKOUT->main", noCheckoutEnv, wtDir, claudePayload("Edit", wtDir, mainTracker), false},
		{"claude notebook->main", wtEnv, wtDir, claudePayload("NotebookEdit", wtDir, mainTracker), false},
		{"claude relative->main", wtEnv, wtDir, claudePayload("Write", wtDir, "../../README.md"), false},
		{"claude worktree cwd moved to main", wtEnv, mainDir, claudePayload("Edit", mainDir, mainTracker), false},
		{"agy worktree->main", wtEnv, wtDir, agyPayload(wtDir, mainTracker), true},
		{"claude dispatched->main", dispEnv, mainDir, claudePayload("Edit", mainDir, mainTracker), false},
		{"agy symlink escape->main", wtEnv, wtDir, agyPayload(wtDir, escapedMain), true},
	} {
		code, out, errText := runCmd(t, zn, []string{"hook", "pre-edit"}, tc.cwd, tc.env, tc.payload)
		if tc.isAgy {
			if code != 0 || !strings.Contains(out, `"decision":"deny"`) {
				t.Errorf("%s: expected agy deny JSON, got code=%d out=%q err=%q", tc.name, code, out, errText)
			}
		} else if code != 2 || !strings.Contains(errText, "refused by z-nile") {
			t.Errorf("%s: expected exit 2 refusal, got code=%d out=%q err=%q", tc.name, code, out, errText)
		}
	}

	// Allowed: worktree file, $ZN_STAGE_DIR, .cache/, and non-dispatched human main checkout edit.
	humanMainEnv := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+mainDir)
	for _, tc := range []struct {
		name    string
		env     []string
		cwd     string
		payload string
	}{
		{"claude worktree own file", wtEnv, wtDir, claudePayload("Edit", wtDir, wtTracker)},
		{"agy dispatched stage file", dispEnv, mainDir, agyPayload(mainDir, stageDoc)},
		{"claude dispatched cache file", dispEnv, mainDir, claudePayload("Write", mainDir, cacheNote)},
		{"claude human main checkout", humanMainEnv, mainDir, claudePayload("Edit", mainDir, mainTracker)},
	} {
		code, out, errText := runCmd(t, zn, []string{"hook", "pre-edit"}, tc.cwd, tc.env, tc.payload)
		if code != 0 || strings.Contains(out, `"decision":"deny"`) {
			t.Errorf("%s: expected allow, got code=%d out=%q err=%q", tc.name, code, out, errText)
		}
	}

	// Execute scripts/hooks/pre-edit.sh end-to-end inside a fixture copy pointing at the built zn binary.
	writeFile(t, filepath.Join(wtDir, "scripts", "hooks", "pre-edit.sh"), string(scriptRaw), 0o755)
	cpuRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "lib", "cpu.sh"))
	if err != nil {
		t.Fatalf("read z-nile/lib/cpu.sh: %v", err)
	}
	writeFile(t, filepath.Join(wtDir, "z-nile", "lib", "cpu.sh"), string(cpuRaw), 0o644)
	writeFile(t, filepath.Join(wtDir, "zn"), "#!/bin/sh\nexec \""+zn+"\" \"$@\"\n", 0o755)
	code, out, errText := runCmd(t, "bash", []string{filepath.Join(wtDir, "scripts", "hooks", "pre-edit.sh")}, wtDir, noCheckoutEnv, claudePayload("Edit", wtDir, mainTracker))
	if code != 2 || !strings.Contains(errText, "refused by z-nile") {
		t.Errorf("pre-edit.sh end-to-end refusal failed: code=%d out=%q err=%q", code, out, errText)
	}
}

// TestD0738AC3_PreBashRefusesMainGitMutationsAndRedirects verifies zn hook pre-bash refuses git mutations
// targeting main (including -C, .worktree container, GIT_WORK_TREE, -c core.worktree, switch, checkout-index,
// and cd <main>) and shell redirects outside .cache/ (incl. post-cd, bare redirects, and sh -c), while allowing
// read-only git, worktree/.cache/$ZN_STAGE_DIR writes, and human main-checkout sessions.
func TestD0738AC3_PreBashRefusesMainGitMutationsAndRedirects(t *testing.T) {
	zn := znBinary(t)
	mainDir, wtDir, stageDir, _, baseEnv := makeRepoWithWorktree(t)

	claudeBash := func(cwd, cmd string) string {
		b, _ := json.Marshal(map[string]any{
			"tool_name":  "Bash",
			"cwd":        cwd,
			"tool_input": map[string]any{"command": cmd},
		})
		return string(b)
	}
	agyBash := func(cwd, cmd string) string {
		b, _ := json.Marshal(map[string]any{
			"hookEventName": "PreToolUse",
			"cwd":           cwd,
			"toolCall":      map[string]any{"args": map[string]any{"CommandLine": cmd}},
		})
		return string(b)
	}

	// Realistic linked-worktree ZN_CHECKOUT points at wtDir.
	wtEnv := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+wtDir)
	noCheckoutEnv := append([]string{}, baseEnv...)
	humanMainEnv := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+mainDir)
	dispEnv := append(append([]string{}, baseEnv...),
		"ZN_CHECKOUT="+mainDir,
		"ZN_DISPATCH=1",
		"ZN_STAGE_DIR="+stageDir,
		"ZN_STAGE_ROOT="+mainDir,
	)

	wtExportedWTEnv := append(append([]string{}, wtEnv...), "GIT_WORK_TREE="+mainDir)
	// Refused commands.
	for _, tc := range []struct {
		name  string
		env   []string
		cwd   string
		cmd   string
		isAgy bool
	}{
		{"git restore main", wtEnv, wtDir, "git -C " + mainDir + " restore README.md", false},
		{"exported GIT_WORK_TREE restore", wtExportedWTEnv, wtDir, "git restore README.md", false},
		{"exported GIT_WORK_TREE redirect main", wtExportedWTEnv, wtDir, "echo bad > " + filepath.Join(mainDir, "README.md"), false},
		{"git checkout main", wtEnv, wtDir, "git -C " + mainDir + " checkout -- README.md", true},
		{"git reset main", wtEnv, wtDir, "git -C " + mainDir + " reset --hard HEAD", false},
		{"git clean main", wtEnv, wtDir, "git -C " + mainDir + " clean -fd", false},
		{"git apply main", wtEnv, wtDir, "git -C " + mainDir + " apply foo.patch", false},
		{"git switch main", wtEnv, wtDir, "git -C " + mainDir + " switch --detach HEAD", false},
		{"git checkout-index main", wtEnv, wtDir, "git -C " + mainDir + " checkout-index -f README.md", false},
		{"git reset .worktree container", wtEnv, wtDir, "git -C " + filepath.Join(mainDir, ".worktree") + " reset --hard HEAD", false},
		{"GIT_WORK_TREE restore main", wtEnv, wtDir, "GIT_WORK_TREE=" + mainDir + " git restore README.md", false},
		{"-c core.worktree restore main", wtEnv, wtDir, "git -c core.worktree=" + mainDir + " restore README.md", false},
		{"cd main then git restore", wtEnv, wtDir, "cd " + mainDir + " && git restore README.md", false},
		{"unset ZN_CHECKOUT git restore main", noCheckoutEnv, wtDir, "git -C " + mainDir + " restore README.md", false},
		{"redirect absolute main", wtEnv, wtDir, "echo bad > " + filepath.Join(mainDir, "README.md"), false},
		{"redirect append main", dispEnv, mainDir, "echo bad >> " + filepath.Join(mainDir, ".trackers", "z-nile", "issues", "active", "c0010", "c0010.md"), true},
		{"redirect relative main from wt", wtEnv, wtDir, "echo bad > ../../README.md", false},
		{"cd ../.. then relative redirect", wtEnv, wtDir, "cd ../.. && echo bad > README.md", false},
		{"bare redirect main", wtEnv, wtDir, "> " + filepath.Join(mainDir, "README.md"), false},
		{"sh -c redirect main", wtEnv, wtDir, "sh -c 'echo bad > " + filepath.Join(mainDir, "README.md") + "'", false},
	} {
		payload := claudeBash(tc.cwd, tc.cmd)
		if tc.isAgy {
			payload = agyBash(tc.cwd, tc.cmd)
		}
		code, out, errText := runCmd(t, zn, []string{"hook", "pre-bash"}, tc.cwd, tc.env, payload)
		if tc.isAgy {
			if code != 0 || !strings.Contains(out, `"decision":"deny"`) {
				t.Errorf("%s: expected agy deny JSON, got code=%d out=%q err=%q", tc.name, code, out, errText)
			}
		} else if code != 2 || !strings.Contains(errText, "refused by z-nile") {
			t.Errorf("%s: expected exit 2 refusal, got code=%d out=%q err=%q", tc.name, code, out, errText)
		}
	}

	// Allowed commands.
	for _, tc := range []struct {
		name string
		env  []string
		cwd  string
		cmd  string
	}{
		{"git status main", wtEnv, wtDir, "git -C " + mainDir + " status"},
		{"git rev-parse main", wtEnv, wtDir, "git -C " + mainDir + " rev-parse HEAD"},
		{"git restore own worktree", wtEnv, wtDir, "git -C " + wtDir + " restore README.md"},
		{"redirect into cache", dispEnv, mainDir, "echo ok > " + filepath.Join(mainDir, ".cache", "dispatch", "d0738", "out.txt")},
		{"redirect into stage dir", dispEnv, mainDir, "echo ok > " + filepath.Join(stageDir, "note.txt")},
		{"redirect into own worktree", wtEnv, wtDir, "echo ok > README.md"},
		{"redirect to /dev/null", wtEnv, wtDir, "echo ok > /dev/null"},
		{"human main checkout redirect", humanMainEnv, mainDir, "echo ok > " + filepath.Join(mainDir, "README.md")},
	} {
		code, out, errText := runCmd(t, zn, []string{"hook", "pre-bash"}, tc.cwd, tc.env, claudeBash(tc.cwd, tc.cmd))
		if code != 0 || out != "" {
			t.Errorf("%s: expected allow, got code=%d out=%q err=%q", tc.name, code, out, errText)
		}
	}
}

// TestD0738AC4_BinGitRefusesMainMutations verifies z-nile/bin/git refuses git mutations targeting main
// (including from cwd outside the repo under realistic dispatch env without ZN_CHECKOUT, .worktree container,
// GIT_WORK_TREE, -c core.worktree, switch, checkout-index, and -c alias) without modifying the main checkout,
// while allowing read-only queries and worktree mutations.
func TestD0738AC4_BinGitRefusesMainMutations(t *testing.T) {
	top := repoRoot(t)
	zn := znBinary(t)
	mainDir, wtDir, _, gitBin, baseEnv := makeRepoWithWorktree(t)

	// Install a fixture copy of z-nile/bin/git pointing at the freshly built zn binary so the real repo is never touched.
	fx := physDir(t, t.TempDir())
	outsideDir := physDir(t, t.TempDir())
	binGit := filepath.Join(fx, "z-nile", "bin", "git")
	rawBinGit, err := os.ReadFile(filepath.Join(top, "z-nile", "bin", "git"))
	if err != nil {
		t.Fatalf("read z-nile/bin/git: %v", err)
	}
	writeFile(t, binGit, string(rawBinGit), 0o755)
	writeFile(t, filepath.Join(fx, "zn"), "#!/bin/sh\nexec \""+zn+"\" \"$@\"\n", 0o755)

	dirtyMain := filepath.Join(mainDir, "README.md")
	writeFile(t, dirtyMain, "keep-dirty\n", 0o644)
	untracked := filepath.Join(mainDir, "untracked.txt")
	writeFile(t, untracked, "keep-untracked\n", 0o644)
	patchFile := filepath.Join(mainDir, ".cache", "valid.patch")
	writeFile(t, patchFile, "diff --git a/applied.txt b/applied.txt\nnew file mode 100644\nindex 0000000..3b18e51\n--- /dev/null\n+++ b/applied.txt\n@@ -0,0 +1 @@\n+hello world\n", 0o644)

	// Realistic dispatch env: NO synthetic ZN_CHECKOUT.
	env := append(append([]string{}, baseEnv...),
		"ZN_REAL_GIT="+gitBin,
		"ZN_DISPATCH=1",
		"ZN_DISPATCH_HOME="+filepath.Join(mainDir, ".cache", "dispatch"),
	)

	for _, tc := range []struct {
		name  string
		cwd   string
		extra []string
		args  []string
	}{
		{"restore main", wtDir, nil, []string{"-C", mainDir, "restore", "README.md"}},
		{"checkout main", wtDir, nil, []string{"-C", mainDir, "checkout", "--", "README.md"}},
		{"reset main", wtDir, nil, []string{"-C", mainDir, "reset", "--hard", "HEAD"}},
		{"clean main", wtDir, nil, []string{"-C", mainDir, "clean", "-fd"}},
		{"apply main", wtDir, nil, []string{"-C", mainDir, "apply", patchFile}},
		{"switch main", wtDir, nil, []string{"-C", mainDir, "switch", "--detach", "HEAD"}},
		{"checkout-index main", wtDir, nil, []string{"-C", mainDir, "checkout-index", "-f", "README.md"}},
		{"reset .worktree container", wtDir, nil, []string{"-C", filepath.Join(mainDir, ".worktree"), "reset", "--hard", "HEAD"}},
		{"restore from outside cwd", outsideDir, nil, []string{"-C", mainDir, "restore", "README.md"}},
		{"GIT_WORK_TREE restore main", wtDir, []string{"GIT_WORK_TREE=" + mainDir}, []string{"restore", "README.md"}},
		{"-c core.worktree restore main", wtDir, nil, []string{"-c", "core.worktree=" + mainDir, "restore", "README.md"}},
		{"-c alias restore main", wtDir, nil, []string{"-C", mainDir, "-c", "alias.r=restore", "r", "README.md"}},
	} {
		runEnv := append(append([]string{}, env...), tc.extra...)
		code, out, errText := runCmd(t, binGit, tc.args, tc.cwd, runEnv, "")
		if code == 0 || !strings.Contains(strings.ToLower(errText), "refused") {
			t.Errorf("%s (%v): expected refusal exit != 0, got code=%d out=%q err=%q", tc.name, tc.args, code, out, errText)
		}
		got, _ := os.ReadFile(dirtyMain)
		if string(got) != "keep-dirty\n" {
			t.Fatalf("main checkout README.md was mutated by %s: got %q", tc.name, string(got))
		}
	}
	if _, err := os.Stat(filepath.Join(mainDir, "applied.txt")); err == nil {
		t.Fatalf("git apply mutated main checkout by creating applied.txt")
	}
	if _, err := os.Stat(untracked); err != nil {
		t.Fatalf("untracked file in main checkout was removed: %v", err)
	}

	// Read-only git -C <main> status stays allowed.
	if code, out, errText := runCmd(t, binGit, []string{"-C", mainDir, "status", "--short"}, wtDir, env, ""); code != 0 {
		t.Errorf("read-only git -C main status failed: code=%d out=%q err=%q", code, out, errText)
	}
	// Worktree mutation stays allowed.
	wtReadme := filepath.Join(wtDir, "README.md")
	writeFile(t, wtReadme, "wt-dirty\n", 0o644)
	if code, out, errText := runCmd(t, binGit, []string{"-C", wtDir, "restore", "README.md"}, wtDir, env, ""); code != 0 {
		t.Errorf("worktree git restore failed: code=%d out=%q err=%q", code, out, errText)
	}
	if got, _ := os.ReadFile(wtReadme); string(got) != "original\n" {
		t.Errorf("worktree restore did not revert wt README.md: got %q", string(got))
	}
}
