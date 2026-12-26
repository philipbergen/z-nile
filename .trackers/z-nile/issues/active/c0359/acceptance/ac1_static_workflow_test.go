// c0359 AC1: .github/workflows/static.yml is valid YAML defining a required-check-ready `static` job running
// stylua --check and selene --quiet over changed .luau files (all tracked .luau files on workflow_dispatch or
// stylua.toml/selene.toml change), without touching deploy.yml or failing open.
// SEQUESTERED: check.sh runs it with C0359_TOP set.
package c0359_ac1_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type ghStep struct {
	Uses string            `json:"uses"`
	Run  string            `json:"run"`
	With map[string]any    `json:"with"`
	Env  map[string]string `json:"env"`
	If   string            `json:"if"`
	COE  bool              `json:"continue-on-error"`
}

type ghJob struct {
	If     string   `json:"if"`
	COE    bool     `json:"continue-on-error"`
	RunsOn string   `json:"runs-on"`
	Steps  []ghStep `json:"steps"`
}

type ghWorkflow struct {
	Name        string            `json:"name"`
	On          map[string]any    `json:"on"`
	Permissions map[string]string `json:"permissions"`
	Jobs        map[string]ghJob  `json:"jobs"`
}

func c0359Top(t *testing.T) string {
	t.Helper()
	top := os.Getenv("C0359_TOP")
	if top == "" {
		t.Fatal("C0359_TOP is not set")
	}
	return top
}

func c0359CleanEnv(extra map[string]string) []string {
	var out []string
	var keptPath []string
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == "PATH" {
			for _, seg := range filepath.SplitList(v) {
				if strings.HasSuffix(filepath.ToSlash(seg), "z-nile/bin") {
					continue
				}
				keptPath = append(keptPath, seg)
			}
			continue
		}
		if strings.HasPrefix(k, "GIT_") && k != "GIT_CEILING_DIRECTORIES" || k == "GITHUB_EVENT_NAME" || k == "PR_BASE" || k == "PR_HEAD" || k == "BASE" || k == "HEAD" {
			continue
		}
		if _, override := extra[k]; override {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"PATH="+strings.Join(keptPath, string(os.PathListSeparator)),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

func c0359DecodeYAML(t *testing.T, path string) ghWorkflow {
	t.Helper()
	luneScript := `
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local v = serde.decode("yaml", fs.readFile(process.env.C0359_YAML_PATH))
if v[true] ~= nil and v.on == nil then
	v.on = v[true]
	v[true] = nil
end
print(serde.encode("json", v))
`
	cmd := exec.Command("lune", "run", "-")
	cmd.Stdin = strings.NewReader(luneScript)
	cmd.Env = c0359CleanEnv(map[string]string{"C0359_YAML_PATH": path})
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("decode YAML %s via lune: %v\n%s", path, err, string(out))
	}
	var wf ghWorkflow
	if err := json.Unmarshal(out, &wf); err != nil {
		t.Fatalf("unmarshal decoded YAML %s: %v\n%s", path, err, string(out))
	}
	return wf
}

func c0359Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = c0359CleanEnv(nil)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func c0359Write(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func c0359ExpandExpr(s, event, prBase, prHead string) string {
	s = strings.ReplaceAll(s, "${{ github.event_name }}", event)
	s = strings.ReplaceAll(s, "${{ github.event.pull_request.base.sha }}", prBase)
	s = strings.ReplaceAll(s, "${{ github.event.pull_request.head.sha }}", prHead)
	return s
}

func c0359RunCheckScript(t *testing.T, dir string, step ghStep, event, prBase, prHead string) (string, error) {
	t.Helper()
	// Substitute GitHub Actions expressions for the fixture run in both step.Run and step.Env without pinning variable names.
	s := c0359ExpandExpr(step.Run, "$GITHUB_EVENT_NAME", "$PR_BASE", "$PR_HEAD")
	extra := map[string]string{
		"GITHUB_EVENT_NAME": event,
		"PR_BASE":           prBase,
		"PR_HEAD":           prHead,
	}
	for k, v := range step.Env {
		extra[k] = c0359ExpandExpr(v, event, prBase, prHead)
	}
	cmd := exec.Command("bash", "-c", s)
	cmd.Dir = dir
	cmd.Env = c0359CleanEnv(extra)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func c0359SeedRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	c0359Git(t, dir, "init", "-q", "-b", "main")
	c0359Write(t, dir, "stylua.toml", "indent_type = \"Tabs\"\ncolumn_width = 110\n")
	c0359Write(t, dir, "selene.toml", "std = \"roblox\"\n[rules]\nshadowing = \"warn\"\nunused_variable = \"deny\"\n")
	c0359Write(t, dir, "old.luau", "--!strict\nlocal _ = 1\n")
	c0359Write(t, dir, "keep.luau", "--!strict\nlocal _ = 2\n")
	c0359Git(t, dir, "add", "-A")
	c0359Git(t, dir, "commit", "-qm", "base")
	return dir, c0359Git(t, dir, "rev-parse", "HEAD")
}

func c0359MakePRMerge(t *testing.T, dir, base string, mainFiles, prFiles map[string]string) (mainSHA, prSHA string) {
	t.Helper()
	// Create PR branch from base.
	c0359Git(t, dir, "checkout", "-q", "-b", "pr", base)
	for rel, content := range prFiles {
		if content == "" {
			c0359Git(t, dir, "rm", "-qf", rel)
		} else {
			c0359Write(t, dir, rel, content)
		}
	}
	c0359Git(t, dir, "add", "-A")
	c0359Git(t, dir, "commit", "-qm", "pr")
	prSHA = c0359Git(t, dir, "rev-parse", "HEAD")

	// Advance main independently.
	c0359Git(t, dir, "checkout", "-q", "main")
	for rel, content := range mainFiles {
		if content == "" {
			c0359Git(t, dir, "rm", "-qf", rel)
		} else {
			c0359Write(t, dir, rel, content)
		}
	}
	if len(mainFiles) > 0 {
		c0359Git(t, dir, "add", "-A")
		c0359Git(t, dir, "commit", "-qm", "main advance")
	}
	mainSHA = c0359Git(t, dir, "rev-parse", "HEAD")

	// Checkout detached merge commit (matching actions/checkout@v4 refs/pull/<N>/merge).
	c0359Git(t, dir, "checkout", "-q", "--detach", mainSHA)
	c0359Git(t, dir, "merge", "-q", "--no-ff", "--no-edit", prSHA)
	return mainSHA, prSHA
}

func TestC0359AC1_StaticWorkflow(t *testing.T) {
	t.Parallel()
	top := c0359Top(t)
	staticPath := filepath.Join(top, ".github", "workflows", "static.yml")
	wf := c0359DecodeYAML(t, staticPath)

	if _, hasWD := wf.On["workflow_dispatch"]; !hasWD {
		t.Error("static.yml missing workflow_dispatch trigger")
	}
	prRaw, ok := wf.On["pull_request"].(map[string]any)
	if !ok {
		t.Fatal("static.yml missing pull_request trigger mapping")
	}
	rawTypes, _ := prRaw["types"].([]any)
	var types []string
	for _, x := range rawTypes {
		if s, ok := x.(string); ok {
			types = append(types, s)
		}
	}
	for _, want := range []string{"opened", "synchronize", "reopened", "ready_for_review"} {
		if !slices.Contains(types, want) {
			t.Errorf("static.yml pull_request.types missing %q (got %v)", want, types)
		}
	}
	if wf.Permissions["contents"] != "read" || len(wf.Permissions) != 1 {
		t.Errorf("static.yml permissions = %v, want only contents: read", wf.Permissions)
	}
	if len(wf.Jobs) != 1 {
		t.Errorf("static.yml jobs = %v, want only job static", wf.Jobs)
	}
	job, ok := wf.Jobs["static"]
	if !ok {
		t.Fatal("static.yml missing job `static`")
	}
	if job.COE {
		t.Error("static.yml job `static` must not set continue-on-error")
	}
	if strings.Contains(job.If, "draft") || strings.Contains(strings.ToLower(strings.TrimSpace(job.If)), "false") {
		t.Errorf("static.yml job `static` must not skip drafts or disable runs (if=%q)", job.If)
	}

	var sawCheckout, sawSetup bool
	var checkStep ghStep
	for _, step := range job.Steps {
		if strings.TrimSpace(step.If) != "" {
			t.Errorf("static.yml step must not set if (got %q)", step.If)
		}
		if step.COE {
			t.Errorf("static.yml step must not set continue-on-error: %+v", step)
		}
		if strings.Contains(step.Uses, "setup-rokit") {
			t.Error("static.yml must not use setup-rokit")
		}
		if strings.Contains(step.Run, "|| true") {
			t.Errorf("static.yml step must not contain '|| true': %s", step.Run)
		}
		if strings.HasPrefix(step.Uses, "actions/checkout@") {
			if depth, ok := step.With["fetch-depth"].(float64); ok && depth == 0 {
				sawCheckout = true
			}
		}
		if strings.TrimSpace(step.Run) == "z-nile/setup.sh --tools" && step.Env["GH_TOKEN"] == "${{ github.token }}" {
			sawSetup = true
		}
		if strings.Contains(step.Run, "stylua --check") && strings.Contains(step.Run, "selene --quiet") {
			checkStep = step
		}
	}
	if !sawCheckout {
		t.Error("static.yml must run actions/checkout with numeric fetch-depth: 0")
	}
	if !sawSetup {
		t.Error("static.yml must bootstrap with `z-nile/setup.sh --tools` and GH_TOKEN: ${{ github.token }}")
	}
	if checkStep.Run == "" {
		t.Fatal("static.yml missing check step running both `stylua --check` and `selene --quiet`")
	}

	// Execute the parsed check step script across all 7 contract scenarios.
	t.Run("unformatted tracker spec fails", func(t *testing.T) {
		t.Parallel()
		dir, base := c0359SeedRepo(t)
		mainSHA, prSHA := c0359MakePRMerge(t, dir, base, nil, map[string]string{
			".trackers/z-nile/issues/c0010/acceptance/bad.spec.luau": "local _=1\n",
		})
		if out, err := c0359RunCheckScript(t, dir, checkStep, "pull_request", mainSHA, prSHA); err == nil {
			t.Fatalf("expected failure on unformatted tracker spec, got pass:\n%s", out)
		}
	})

	t.Run("selene warning-only fails", func(t *testing.T) {
		t.Parallel()
		dir, base := c0359SeedRepo(t)
		mainSHA, prSHA := c0359MakePRMerge(t, dir, base, nil, map[string]string{
			".trackers/z-nile/issues/c0010/acceptance/warn.spec.luau": "--!strict\nlocal a = 1\nlocal function f()\n\tlocal a = 2\n\treturn a\nend\nreturn f, a\n",
		})
		if out, err := c0359RunCheckScript(t, dir, checkStep, "pull_request", mainSHA, prSHA); err == nil {
			t.Fatalf("expected failure on selene warning-only file, got pass:\n%s", out)
		}
	})

	t.Run("clean addition and deletion passes", func(t *testing.T) {
		t.Parallel()
		dir, base := c0359SeedRepo(t)
		mainSHA, prSHA := c0359MakePRMerge(t, dir, base, nil, map[string]string{
			".trackers/z-nile/issues/c0010/acceptance/ok.spec.luau": "--!strict\nlocal _ = 1\n",
			"old.luau": "",
		})
		if out, err := c0359RunCheckScript(t, dir, checkStep, "pull_request", mainSHA, prSHA); err != nil {
			t.Fatalf("expected pass on clean add + delete: %v\n%s", err, out)
		}
	})

	t.Run("non-luau PR prints message and passes", func(t *testing.T) {
		t.Parallel()
		dir, base := c0359SeedRepo(t)
		mainSHA, prSHA := c0359MakePRMerge(t, dir, base, nil, map[string]string{
			"README.md": "hello\n",
		})
		out, err := c0359RunCheckScript(t, dir, checkStep, "pull_request", mainSHA, prSHA)
		if err != nil || !strings.Contains(out, "No .luau files to check.") {
			t.Fatalf("expected 'No .luau files to check.' and exit 0, got err=%v out=%q", err, out)
		}
	})

	t.Run("stale PR merged onto newer main ignores unrelated main edits", func(t *testing.T) {
		t.Parallel()
		dir, base := c0359SeedRepo(t)
		mainSHA, prSHA := c0359MakePRMerge(t, dir, base,
			map[string]string{
				"keep.luau": "local _=999\n", // unformatted on main, untouched by PR
				"old.luau":  "",              // deleted on main, untouched by PR
			},
			map[string]string{
				"README.md": "docs only\n",
			},
		)
		if out, err := c0359RunCheckScript(t, dir, checkStep, "pull_request", mainSHA, prSHA); err != nil {
			t.Fatalf("stale PR wrongly checked main's unrelated files: %v\n%s", err, out)
		}
	})

	t.Run("stylua.toml change checks all tracked luau files", func(t *testing.T) {
		t.Parallel()
		dir, base := c0359SeedRepo(t)
		c0359Write(t, dir, "existing_bad.luau", "local _=1\n")
		c0359Git(t, dir, "add", "existing_bad.luau")
		c0359Git(t, dir, "commit", "-qm", "pre-existing bad")
		newBase := c0359Git(t, dir, "rev-parse", "HEAD")
		mainSHA, prSHA := c0359MakePRMerge(t, dir, newBase, nil, map[string]string{
			"stylua.toml": "indent_type = \"Tabs\"\ncolumn_width = 100\n",
		})
		_ = base
		if out, err := c0359RunCheckScript(t, dir, checkStep, "pull_request", mainSHA, prSHA); err == nil {
			t.Fatalf("expected stylua.toml PR to fail on pre-existing unformatted file, got pass:\n%s", out)
		}
	})

	t.Run("workflow_dispatch checks all tracked luau files", func(t *testing.T) {
		t.Parallel()
		dir, base := c0359SeedRepo(t)
		c0359Write(t, dir, "existing_bad.luau", "local _=1\n")
		c0359Git(t, dir, "add", "existing_bad.luau")
		c0359Git(t, dir, "commit", "-qm", "pre-existing bad")
		head := c0359Git(t, dir, "rev-parse", "HEAD")
		if out, err := c0359RunCheckScript(t, dir, checkStep, "workflow_dispatch", base, head); err == nil {
			t.Fatalf("expected workflow_dispatch to fail on pre-existing unformatted file, got pass:\n%s", out)
		}
	})

	// deploy.yml must remain free of a static job.
	deployWF := c0359DecodeYAML(t, filepath.Join(top, ".github", "workflows", "deploy.yml"))
	if _, hasStatic := deployWF.Jobs["static"]; hasStatic {
		t.Error("deploy.yml must not define a `static` job")
	}
}
