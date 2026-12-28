package d0828_acceptance_test

// Shared black-box fixture for d0828's acceptance tests: builds ./cmd/zn once per test binary
// (cleaned up in TestMain) and creates throwaway linked-worktree git repositories with an origin
// under t.TempDir() (which check.sh points inside z-nile/.cache). Nothing writes outside the temp dir.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	buildDir  string
	builtZn   string
	buildErr  string
)

// TestMain cleans up the temporary directory holding the compiled zn binary.
func TestMain(m *testing.M) {
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

var isolatedEnvVars = []string{
	"ZN_PUBLISH_BROKER", "ZN_PUBLISH_TOKEN", "ZN_DISPATCH", "ZN_DISPATCH_DIR", "ZN_AGENT_GH_TOKEN", "GH_TOKEN", "GITHUB_TOKEN",
	"ZN_CLI", "ZN_DISPATCH_CLI", "ZN_HEADLESS", "ZN_DISPATCH_HOME", "ZN_DISPATCHER_PID", "ZN_VIA",
	"ZN_PROOF_CACHE", "ZN_PROOF_CACHE_DIR", "ZN_STATIC_CACHE", "ZN_STATIC_CACHE_DIR", "ZN_GO_TEST_CACHE", "ZN_LUAU_SPECS",
	"ZN_MUTANTS", "ZN_LESSONS_HARVEST", "ZN_PRE_CODE_APPROVAL", "ZN_STAGE_DIR", "ZN_STAGE_ROOT",
	"ZN_APPROVE_SESSION", "ZN_ACTOR", "ZN_REAL_GIT", "ZN_REAL_GH", "ZN_TOP", "ZN_CWD", "ZN_TRAIN", "ZN_LIVE",
	"CLAUDECODE", "AI_AGENT", "CLAUDE_CODE_SESSION_ID", "CURSOR_AGENT", "GROK_SESSION_ID",
	"KIMI_SESSION_ID", "KIMI_CODE_SESSION_ID", "ANTIGRAVITY_AGENT", "ANTIGRAVITY_CONVERSATION_ID",
	"ANTIGRAVITY_APP_DATA_DIR", "ZN_ACCOUNT", "ZN_ROOT", "GH_CONFIG_DIR", "GIT_CEILING_DIRECTORIES",
	"HOME", "XDG_CONFIG_HOME", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM",
	"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL",
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
}

const (
	agyConvID      = "00000000-0000-4000-8000-000000000828"
	sessionModel   = "gemini-helium-high"
	reviewModel    = "gemini-4-neon-high"
	wrongModel     = "gemini-4-neon-medium"
	testModelsTOML = `[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-low", "gemini-4-neon-medium", "gemini-4-neon-high"]
xlight = { model = "gemini-helium-low" }
light  = { model = "gemini-helium-medium" }
heavy  = { model = "gemini-helium-high" }
ultra  = { model = "gemini-helium-xhigh" }

[clis.agy.review]
light = { model = "gemini-4-neon-low" }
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
	testProjectsTOML = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
)

func resolveRepoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	cur := wd
	for {
		if _, err := os.Stat(filepath.Join(cur, "z-nile", "go", "go.mod")); err == nil {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			t.Fatalf("could not locate repository root from %s", wd)
		}
		cur = parent
	}
}

func znBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		root := resolveRepoRoot(t)
		dir, err := os.MkdirTemp("", "d0828-zn-bin-")
		if err != nil {
			buildErr = fmt.Sprintf("mkdtemp: %v", err)
			return
		}
		buildDir = dir
		bin := filepath.Join(dir, "zn")
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", "build", "-o", bin, "./cmd/zn")
		cmd.Dir = filepath.Join(root, "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
		out, err := cmd.CombinedOutput()
		if err != nil {
			buildErr = fmt.Sprintf("go build ./cmd/zn: %v\n%s", err, string(out))
			return
		}
		builtZn = bin
	})
	if buildErr != "" {
		t.Fatal(buildErr)
	}
	return builtZn
}

func cleanPATH() string {
	var parts []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(filepath.Clean(p)), "z-nile/bin") {
			continue
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

func realGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, p := range filepath.SplitList(cleanPATH()) {
		cand := filepath.Join(p, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatalf("git not found")
	return "git"
}

func mergedCeilings(existing, add string) string {
	if existing == "" {
		return add
	}
	for _, part := range strings.Split(existing, string(os.PathListSeparator)) {
		if part == add {
			return existing
		}
	}
	return existing + string(os.PathListSeparator) + add
}

func cleanBaseEnv(t *testing.T, homeDir, ceiling string) []string {
	t.Helper()
	skip := make(map[string]bool, len(isolatedEnvVars)+1)
	for _, k := range isolatedEnvVars {
		skip[k] = true
	}
	skip["PATH"] = true
	existingCeil := os.Getenv("GIT_CEILING_DIRECTORIES")
	var env []string
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || skip[k] {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"PATH="+cleanPATH(),
		"GIT_CEILING_DIRECTORIES="+mergedCeilings(existingCeil, ceiling),
		"GIT_TERMINAL_PROMPT=0",
		"HOME="+homeDir,
		"XDG_CONFIG_HOME="+filepath.Join(homeDir, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Fixture User",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture User",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"ZN_LIVE=off",
	)
	return env
}

type fixture struct {
	t         *testing.T
	tmp       string
	origin    string
	main      string
	wt        string
	appDir    string
	finishSHA string
	baseEnv   []string
	agyEnv    []string
	gitBin    string
	znBin     string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	appDir := filepath.Join(tmp, "agy-app")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	baseEnv := cleanBaseEnv(t, homeDir, tmp)
	agyEnv := append(append([]string{}, baseEnv...),
		"ZN_CLI=agy",
		"ANTIGRAVITY_APP_DATA_DIR="+appDir,
		"ANTIGRAVITY_CONVERSATION_ID="+agyConvID,
	)
	f := &fixture{
		t:       t,
		tmp:     tmp,
		origin:  filepath.Join(tmp, "origin.git"),
		main:    filepath.Join(tmp, "main"),
		wt:      filepath.Join(tmp, "wt-R0010"),
		appDir:  appDir,
		baseEnv: baseEnv,
		agyEnv:  agyEnv,
		gitBin:  realGit(t),
		znBin:   znBinary(t),
	}

	// Write agy transcript with the writing model (different from reviewModel so modelguard checks the recorded review).
	txPath := filepath.Join(appDir, "brain", agyConvID, ".system_generated", "logs", "transcript.jsonl")
	f.writeAbs(txPath, fmt.Sprintf(`{"type":"PLANNER_RESPONSE","status":"DONE","model":%q}`+"\n", sessionModel))

	f.mustGit(tmp, "init", "-q", "--bare", "-b", "main", f.origin)
	f.mustGit(tmp, "clone", "-q", f.origin, f.main)
	f.mustGit(f.main, "checkout", "-q", "-B", "main")

	f.writeMain(".models.toml", testModelsTOML)
	f.writeMain("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\npre_code_approval = \"off\"\n")
	f.writeMain("z-nile/projects.toml", testProjectsTOML)
	f.writeMain(".trackers/next", "issue 500 seed\nraft 500 seed\n")
	f.writeMain(".trackers/z-nile/rafts/active/R0010/R0010.md",
		"---\nid: R0010\ntype: feature\ntitle: Review stack\nslug: review-stack\nlayers: reviewed\nissues: [f0010]\nrisk: risky\ndesign: ready\ncreated: 2026-12-27\nstatus: active\n---\n\n# R0010: Review stack\n\n## Order & dependencies\nf0010\n")
	f.writeMain(".trackers/z-nile/issues/active/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Risky layer\nslug: risky-layer\nraft: R0010\ndepends_on: []\nrisk: risky\ndesign: ready\ncreated: 2026-12-27\nstatus: active\n---\n\n# f0010: Risky layer\n")
	f.writeMain("z-nile/code.txt", "v1\n")
	f.mustGit(f.main, "add", "-A")
	f.mustGit(f.main, "commit", "-qm", "seed")
	f.mustGit(f.main, "push", "-q", "-u", "origin", "main")

	// Linked worktree on layer branch R0010/1/f0010 with one finished commit.
	f.mustGit(f.main, "worktree", "add", "-q", "-b", "R0010/1/f0010", f.wt, "main")
	f.writeWT("z-nile/code.txt", "v2\n")
	f.mustGit(f.wt, "add", "-A")
	f.mustGit(f.wt, "commit", "-qm", "f0010: Risky layer")
	f.finishSHA = strings.TrimSpace(f.mustGit(f.wt, "rev-parse", "HEAD"))
	return f
}

func (f *fixture) writeAbs(p, content string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) writeMain(rel, content string) {
	f.t.Helper()
	f.writeAbs(filepath.Join(f.main, filepath.FromSlash(rel)), content)
}

func (f *fixture) writeWT(rel, content string) {
	f.t.Helper()
	f.writeAbs(filepath.Join(f.wt, filepath.FromSlash(rel)), content)
}

func (f *fixture) mustGit(dir string, args ...string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.gitBin, args...)
	cmd.Dir = dir
	cmd.Env = f.baseEnv
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		f.t.Fatalf("git %v in %s failed: %v\nstdout=%s\nstderr=%s", args, dir, err, out.String(), errBuf.String())
	}
	return out.String()
}

func (f *fixture) runCommit(args ...string) (string, string, int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	full := append([]string{"commit"}, args...)
	cmd := exec.CommandContext(ctx, f.znBin, full...)
	cmd.Dir = f.wt
	cmd.Env = f.agyEnv
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("run zn %v: %v", full, err)
		}
	}
	return out.String(), errBuf.String(), code
}

func (f *fixture) bufferRow(id, subject, model string) string {
	return fmt.Sprintf("1798421369029\trow\tcode-review\t%s\t10.0\t2.0\t10.0\t\t1000\t%s\t\t%s\tR0010/1/f0010\t%s\n", subject, model, id, f.finishSHA)
}

func (f *fixture) writeIssueReview(stem string) string {
	rel := ".trackers/z-nile/issues/active/f0010/" + stem + ".md"
	f.writeWT(rel, fmt.Sprintf("# Review %s\n\nVerdict: approve\nInputs: %s\n", stem, f.finishSHA))
	return rel
}

func (f *fixture) writeFinalReview(stem string) string {
	rel := ".trackers/z-nile/rafts/active/R0010/" + stem + ".md"
	f.writeWT(rel, fmt.Sprintf("# Final Review %s\n\nVerdict: approve\n", stem))
	return rel
}

func (f *fixture) writeDispatchState(id, step, mode, outcome, model string) {
	body := fmt.Sprintf(`{"step":%q,"reviewMode":%q,"outcome":%q,"model":%q,"id":%q}`+"\n", step, mode, outcome, model, id)
	f.writeMain(".cache/dispatch/"+id+"/state.json", body)
}

func (f *fixture) writeFiledLog(id, relReviewPath string) {
	f.writeFiledLogLines(id, relReviewPath)
}

func (f *fixture) writeFiledLogLines(id string, relReviewPaths ...string) {
	var b strings.Builder
	for _, p := range relReviewPaths {
		fmt.Fprintf(&b, "dispatch: the review is %s\n", p)
	}
	f.writeMain(".cache/dispatch/"+id+"/filed.log", b.String())
}
