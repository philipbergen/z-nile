package c0433_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	builtBin  string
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

func znBinary(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("C0433_ZN_BIN"); p != "" {
		return p
	}
	buildOnce.Do(func() {
		goDir := os.Getenv("C0433_GO_DIR")
		if goDir == "" {
			if top := os.Getenv("C0433_TOP"); top != "" {
				goDir = filepath.Join(top, "z-nile", "go")
			}
		}
		if goDir == "" {
			buildErr = fmt.Errorf("neither C0433_ZN_BIN nor C0433_GO_DIR/C0433_TOP is set")
			return
		}
		d, err := os.MkdirTemp("", "c0433-zn-*")
		if err != nil {
			buildErr = err
			return
		}
		buildDir = d
		out := filepath.Join(d, "zn")
		cmd := exec.Command("go", "build", "-o", out, "./cmd/zn")
		cmd.Dir = goDir
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
		var errBuf bytes.Buffer
		cmd.Stderr = &errBuf
		if err := cmd.Run(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %v\n%s", err, errBuf.String())
			return
		}
		builtBin = out
	})
	if buildErr != nil {
		t.Fatalf("%v", buildErr)
	}
	return builtBin
}

const sampleProfilesTOML = `[profiles.full]
review_rounds = 3
raft_required = true
merge = { who = "human", when = "never" }
gate = { finish = "affected", done = "affected", land = "static" }
unapproved_guesses = false

[profiles.fast]
review_rounds = 1
raft_required = false
merge = { who = "dispatch", when = "green" }
gate = { finish = "static", done = "affected", land = "static" }
unapproved_guesses = false

[profiles.zero]
review_rounds = 0
raft_required = false
merge = { who = "agent", when = "green" }
gate = { finish = "static", done = "static", land = "static" }
unapproved_guesses = true

[profiles.relaxed]
review_rounds = 1
raft_required = false
merge = { who = "agent", when = "green" }
gate = { finish = "static", done = "static", land = "static" }
unapproved_guesses = true

[profiles.landfull]
review_rounds = 3
raft_required = true
merge = { who = "human", when = "never" }
gate = { finish = "affected", done = "affected", land = "full" }
unapproved_guesses = false
`

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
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
			t.Fatalf("exec %s %v: %v", name, args, err)
		}
	}
	return code, out.String(), errBuf.String()
}

func cleanTestPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return "/usr/bin:/bin"
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func baseEnv(extra map[string]string) []string {
	skip := map[string]bool{
		"PATH":                        true,
		"ZN_WORK_PROFILE":             true,
		"ZN_LAUNCHER_TOP":             true,
		"ZN_CALLER_CWD":               true,
		"ZN_TOP":                      true,
		"ZN_CWD":                      true,
		"PICKMAN_FENCE_SPECS":         true,
		"ZN_LIVE":                     true,
		"ZN_DISPATCH":                 true,
		"ZN_DISPATCH_DIR":             true,
		"ZN_STAGE_DIR":                true,
		"ZN_PUBLISH_BROKER":           true,
		"ZN_PUBLISH_TOKEN":            true,
		"ZN_REAL_GIT":                 true,
		"ZN_REAL_GH":                  true,
		"ZN_APPROVE_SESSION":          true,
		"CLAUDECODE":                  true,
		"AI_AGENT":                    true,
		"ANTIGRAVITY_AGENT":           true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"ANTIGRAVITY_APP_DATA_DIR":    true,
		"CLAUDE_CODE_SESSION_ID":      true,
		"KIMI_SESSION_ID":             true,
		"GROK_SESSION_ID":             true,
		"ZN_CLI":                      true,
		"ZN_DISPATCH_CLI":             true,
		"ZN_ACCOUNT":                  true,
	}
	env := make([]string, 0, len(os.Environ())+len(extra)+5)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if skip[k] {
			continue
		}
		if _, over := extra[k]; over {
			continue
		}
		env = append(env, kv)
	}
	if _, over := extra["PATH"]; !over {
		env = append(env, "PATH="+cleanTestPath())
	}
	env = append(env,
		"ZN_LIVE=off",
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
	)
	for k, v := range extra {
		env = append(env, k+"="+v)
	}
	return env
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func realGitBin(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	for _, dir := range filepath.SplitList(cleanTestPath()) {
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	}
	return "git"
}

func gitMust(t *testing.T, dir string, args ...string) string {
	t.Helper()
	code, out, errS := runCmd(t, dir, baseEnv(nil), realGitBin(t), args...)
	if code != 0 {
		t.Fatalf("git %v in %s failed (%d): %s\n%s", args, dir, code, out, errS)
	}
	return strings.TrimSpace(out)
}

func seedFixtureRepo(t *testing.T, profilesTOML string, githubLike bool, extra map[string]string) (repo, wt, origin string) {
	t.Helper()
	base := t.TempDir()
	originName := "origin.git"
	if githubLike {
		originName = "github.com-origin.git"
	}
	origin = filepath.Join(base, originName)
	gitMust(t, base, "init", "--bare", "-q", "-b", "main", origin)

	repo = filepath.Join(base, "repo")
	gitMust(t, base, "init", "-q", "-b", "main", repo)
	gitMust(t, repo, "config", "user.name", "Fixture")
	gitMust(t, repo, "config", "user.email", "fixture@example.invalid")

	files := map[string]string{
		".gitignore":                        ".cache/\n",
		".trackers/z-nile/tributaries.toml": "[[tributary]]\nname = \"stewardship\"\npurpose = \"Fixture stewardship\"\n",
		"z-nile/projects.toml":              "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/settings.toml":              "[tracker]\nmode = \"in-repo\"\n",
		".trackers/next":                    "issue 200 alpha\nraft 100 beta\n",
		".trackers/z-nile/issues/c0010/c0010.md": strings.Join([]string{
			"---",
			"id: c0010",
			"type: chore",
			"title: Fixture chore",
			"slug: fixture-chore",
			"raft: ",
			"depends_on: []",
			"tributary: stewardship",
			"emergent: false",
			"design: draft",
			"risk: normal",
			"created: 2026-11-21",
			"idea: challenged",
			"status: new-alpha-beta-gamma",
			"---",
			"",
			"# c0010: Fixture chore",
			"",
			"## Problem",
			"Problem text.",
			"",
			"## Solution",
			"Solution text.",
			"",
			"## Steelman",
			"Premise: none found",
			"",
		}, "\n"),
		".trackers/z-nile/issues/c0010/check.sh": "#!/usr/bin/env bash\nexit 0\n",
		".models.toml": strings.Join([]string{
			"[clis.claude]",
			"xlight = { model = \"claude-haiku-5-5\", effort = \"low\" }",
			"light = { model = \"claude-sonnet-5-5\", effort = \"medium\" }",
			"heavy = { model = \"claude-opus-5-5\", effort = \"high\" }",
			"ultra = { model = \"claude-fable-5-2\", effort = \"high\" }",
			"",
			"[activities.idea]",
			"max_tokens = 100000",
			"all = \"xlight\"",
			"",
			"[activities.idea-challenge]",
			"max_tokens = 100000",
			"all = \"light\"",
			"",
			"[activities.design]",
			"max_tokens = 100000",
			"easy = \"xlight\"",
			"normal = \"heavy\"",
			"risky = \"heavy\"",
			"",
			"[activities.design-review]",
			"max_tokens = 100000",
			"easy = \"light\"",
			"normal = \"heavy\"",
			"risky = \"ultra\"",
			"",
			"[activities.raft]",
			"max_tokens = 100000",
			"easy = \"xlight\"",
			"normal = \"light\"",
			"risky = \"heavy\"",
			"",
			"[activities.raft-review]",
			"max_tokens = 100000",
			"easy = \"light\"",
			"normal = \"heavy\"",
			"risky = \"ultra\"",
			"",
			"[activities.code]",
			"max_tokens = 100000",
			"easy = \"xlight\"",
			"normal = \"light\"",
			"risky = \"heavy\"",
			"",
			"[activities.final-review]",
			"max_tokens = 100000",
			"easy = \"light\"",
			"normal = \"heavy\"",
			"risky = \"ultra\"",
			"",
			"[activities.approve]",
			"max_tokens = 100000",
			"all = \"heavy\"",
			"",
		}, "\n"),
	}
	if profilesTOML != "" {
		files["z-nile/work-profiles.toml"] = profilesTOML
	}
	if top := os.Getenv("C0433_TOP"); top != "" {
		for _, rel := range []string{"z-nile/lib/fence.sh", "z-nile/vendor/marked.umd.js", "z-nile/templates/board.html"} {
			if raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel))); err == nil {
				files[rel] = string(raw)
			}
		}
	}
	for rel, content := range files {
		writeFile(t, repo, rel, content)
	}
	if p := filepath.Join(repo, "z-nile/lib/fence.sh"); fileExists(p) {
		_ = os.Chmod(p, 0o755)
	}
	gitMust(t, repo, "add", "-A")
	gitMust(t, repo, "commit", "-q", "-m", "seed fixture")
	gitMust(t, repo, "remote", "add", "origin", origin)
	gitMust(t, repo, "push", "-q", "-u", "origin", "main")

	wt = filepath.Join(base, "wt")
	gitMust(t, repo, "worktree", "add", "-q", "-b", "work-c0010", wt, "origin/main")
	if len(extra) > 0 {
		for rel, content := range extra {
			writeFile(t, repo, rel, content)
		}
		gitMust(t, repo, "add", "-A")
		gitMust(t, repo, "commit", "-q", "-m", "extra fixture")
		gitMust(t, repo, "push", "-q", "origin", "main")
		gitMust(t, wt, "fetch", "-q", "origin", "main")
		gitMust(t, wt, "merge", "-q", "--ff-only", "origin/main")
	}
	return repo, wt, origin
}

func TestC0433AC1_UnknownProfileRefused(t *testing.T) {
	zn := znBinary(t)
	repo, _, _ := seedFixtureRepo(t, sampleProfilesTOML, false, nil)

	for _, bad := range []string{"bogus", "   "} {
		for _, args := range [][]string{{}, {"version"}, {"list"}, {"work"}, {"board"}} {
			code, _, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": bad}), zn, args...)
			if code == 0 {
				t.Fatalf("zn %v with ZN_WORK_PROFILE=%q succeeded; want non-zero error listing known profiles", args, bad)
			}
			for _, want := range []string{"fast", "full", "landfull", "relaxed", "zero"} {
				if !strings.Contains(errS, want) {
					t.Errorf("zn %v with ZN_WORK_PROFILE=%q stderr missing known profile %q:\n%s", args, bad, want, errS)
				}
			}
		}
	}
}

func TestC0433AC2_UnsetProfileUnchanged(t *testing.T) {
	zn := znBinary(t)
	repo, wt, _ := seedFixtureRepo(t, sampleProfilesTOML, false, nil)

	code, workOut, workErr := runCmd(t, repo, baseEnv(nil), zn, "work")
	if code != 0 {
		t.Fatalf("zn work failed (%d): %s\n%s", code, workOut, workErr)
	}
	if strings.Contains(workOut, "Work profile:") {
		t.Fatalf("zn work with ZN_WORK_PROFILE unset printed Work profile line:\n%s", workOut)
	}

	code, out, errS := runCmd(t, wt, baseEnv(nil), zn, "provenance", "record", "c0010", "unblocked", "--actor", "human:fixture")
	if code != 0 {
		t.Fatalf("zn provenance record failed (%d): %s\n%s", code, out, errS)
	}
	provRaw, err := os.ReadFile(filepath.Join(wt, ".trackers/z-nile/issues/c0010/provenance.md"))
	if err != nil {
		t.Fatalf("read provenance.md: %v", err)
	}
	if strings.Contains(string(provRaw), "profile=") {
		t.Fatalf("unset profile wrote profile= into provenance.md:\n%s", string(provRaw))
	}

	code, out, errS = runCmd(t, wt, baseEnv(nil), zn, "record", "--phase", "test", "--subject", "unit", "--wall", "1.2", "--cpu", "0.5")
	if code != 0 {
		t.Fatalf("zn record failed (%d): %s\n%s", code, out, errS)
	}
	bufRaw, err := os.ReadFile(filepath.Join(wt, ".cache/measure.tsv"))
	if err != nil {
		t.Fatalf("read measure.tsv: %v", err)
	}
	cols := strings.Split(strings.TrimSpace(string(bufRaw)), "\t")
	if len(cols) != 14 {
		t.Fatalf("unset profile measure.tsv row has %d cols, want 14: %q", len(cols), string(bufRaw))
	}
}

func TestC0433AC3_ProfilesFileOriginReadAndValidation(t *testing.T) {
	zn := znBinary(t)
	top := os.Getenv("C0433_TOP")
	if top == "" {
		t.Fatal("C0433_TOP is not set")
	}
	realPath := filepath.Join(top, "z-nile", "work-profiles.toml")
	realRaw, err := os.ReadFile(realPath)
	if err != nil {
		t.Fatalf("missing tracked profiles file %s: %v", realPath, err)
	}
	realRepo, _, _ := seedFixtureRepo(t, string(realRaw), false, nil)
	for _, name := range []string{"full", "standard", "fast"} {
		if c, o, es := runCmd(t, realRepo, baseEnv(map[string]string{"ZN_WORK_PROFILE": name}), zn, "version"); c != 0 {
			t.Errorf("real z-nile/work-profiles.toml rejected shipped profile %q (%d): %s\n%s", name, c, o, es)
		}
	}

	// Working-tree tamper must be ignored when origin exists.
	_, wt, _ := seedFixtureRepo(t, sampleProfilesTOML, false, nil)
	tampered := sampleProfilesTOML + "\n[profiles.localonly]\nreview_rounds = 0\nraft_required = false\nmerge = { who = \"agent\", when = \"green\" }\ngate = { finish = \"static\", done = \"static\", land = \"static\" }\nunapproved_guesses = true\n"
	writeFile(t, wt, "z-nile/work-profiles.toml", tampered)
	code, _, errS := runCmd(t, wt, baseEnv(map[string]string{"ZN_WORK_PROFILE": "localonly"}), zn, "list")
	if code == 0 {
		t.Fatalf("zn accepted working-tree-only profile localonly; must read origin/main:z-nile/work-profiles.toml")
	}
	if !strings.Contains(errS, "fast") || !strings.Contains(errS, "full") {
		t.Errorf("error for localonly should list origin/main profiles:\n%s", errS)
	}

	badConfigs := map[string]struct {
		toml    string
		profile string
	}{
		"unknown-key": {
			toml:    "[profiles.bad]\nreview_rounds = 1\nraft_required = true\nmerge = { who = \"human\", when = \"never\" }\ngate = { finish = \"affected\", done = \"affected\", land = \"static\" }\nunapproved_guesses = false\nextra = 1\n",
			profile: "bad",
		},
		"missing-key": {
			toml:    "[profiles.bad]\nreview_rounds = 1\nraft_required = true\nmerge = { who = \"human\", when = \"never\" }\ngate = { finish = \"affected\", done = \"affected\", land = \"static\" }\n",
			profile: "bad",
		},
		"reserved-none": {
			toml: "[profiles.ok]\nreview_rounds = 1\nraft_required = true\nmerge = { who = \"human\", when = \"never\" }\ngate = { finish = \"affected\", done = \"affected\", land = \"static\" }\nunapproved_guesses = false\n\n" +
				"[profiles.none]\nreview_rounds = 1\nraft_required = true\nmerge = { who = \"human\", when = \"never\" }\ngate = { finish = \"affected\", done = \"affected\", land = \"static\" }\nunapproved_guesses = false\n",
			profile: "ok",
		},
		"bad-merge-combo": {
			toml:    "[profiles.bad]\nreview_rounds = 1\nraft_required = true\nmerge = { who = \"human\", when = \"green\" }\ngate = { finish = \"affected\", done = \"affected\", land = \"static\" }\nunapproved_guesses = false\n",
			profile: "bad",
		},
		"bad-gate-none": {
			toml:    "[profiles.bad]\nreview_rounds = 1\nraft_required = true\nmerge = { who = \"human\", when = \"never\" }\ngate = { finish = \"none\", done = \"affected\", land = \"static\" }\nunapproved_guesses = false\n",
			profile: "bad",
		},
	}
	for name, tc := range badConfigs {
		r, _, _ := seedFixtureRepo(t, tc.toml, false, nil)
		c, _, es := runCmd(t, r, baseEnv(map[string]string{"ZN_WORK_PROFILE": tc.profile}), zn, "list")
		if c == 0 {
			t.Errorf("malformed config %s unexpectedly succeeded:\n%s", name, tc.toml)
		}
		if strings.TrimSpace(es) == "" || strings.Contains(es, "unknown work profile") {
			t.Errorf("malformed config %s failed for the wrong reason (want schema error, not unknown lookup):\n%s", name, es)
		}
	}
}

func TestC0433AC4_WorkerStartupLineAndSettings(t *testing.T) {
	zn := znBinary(t)
	prepDoc := func(id, title, trib, approval, risk string) string {
		lines := []string{
			"---",
			"id: " + id,
			"type: chore",
			"title: " + title,
			"slug: " + id,
			"raft: ",
			"depends_on: []",
			"tributary: " + trib,
			"emergent: false",
			"design: ready",
			"risk: " + risk,
			"size: 20",
			"created: 2026-11-21",
			"idea: challenged",
			"status: prepared-alpha-beta-gamma",
		}
		if approval != "" {
			lines = append(lines, "approval: "+approval)
		}
		lines = append(lines,
			"---",
			"",
			"# "+id+": "+title,
			"",
			"## Problem",
			"Problem text.",
			"",
			"## Solution",
			"Solution text.",
			"",
			"## Steelman",
			"Premise: none found",
			"",
			"## Design",
			"### Touched modules",
			"- `z-nile/go/internal/shared/a.go`",
			"",
			"## Unknowns & experiments",
			"none",
			"",
			"## Regression guard",
			"Overrides: none",
			"",
			"## Test plan",
			"Mutants: mutants.md",
			"",
			"## Acceptance criteria",
			"### Checked",
			"- AC1: works",
			"",
		)
		return strings.Join(lines, "\n")
	}
	validCheck := "#!/usr/bin/env bash\ncheck() { :; }\ncheck \"AC1: works\" true\n"
	extra := map[string]string{
		"z-nile/check.sh":                                         "#!/usr/bin/env bash\nexit 0\n",
		".trackers/z-nile/tributaries.toml":                       "[[tributary]]\nname = \"stewardship\"\npurpose = \"stewardship\"\n\n[[tributary]]\nname = \"other\"\npurpose = \"other\"\n",
		".trackers/z-nile/issues/c0011/c0011.md":                  prepDoc("c0011", "Sibling one", "stewardship", "auto", "normal"),
		".trackers/z-nile/issues/c0011/check.sh":                  validCheck,
		".trackers/z-nile/issues/c0012/c0012.md":                  prepDoc("c0012", "Sibling two", "stewardship", "auto", "normal"),
		".trackers/z-nile/issues/c0012/check.sh":                  validCheck,
		".trackers/z-nile/issues/c0013/c0013.md":                  prepDoc("c0013", "Guessed ticket", "other", "pre-code", "normal"),
		".trackers/z-nile/issues/c0013/check.sh":                  validCheck,
		".trackers/z-nile/issues/c0013/guesses.md":                "# guesses\n- G1 (design, 2026-11-21): Open question. Chose: chosen option. Why: reason.\n",
		".trackers/z-nile/rafts/active/R0020/R0020.md":            "---\nid: R0020\ntype: chore\ntitle: Merge raft\nslug: merge-raft\nissues: [c0020]\ndepends_on: []\ntributary: other\ndesign: ready\ncreated: 2026-11-21\nstatus: active-m-n-o\n---\n\n# R0020: Merge raft\n\n## Theme\nt\n\n## Order & dependencies\no\n",
		".trackers/z-nile/rafts/active/R0020/check.sh":            validCheck,
		".trackers/z-nile/rafts/active/R0020/final-review-001.md": "# Final review 001\n\n## Findings\nnone\n\nVerdict: approve\n",
		".trackers/z-nile/issues/active/c0020/c0020.md":           strings.Replace(prepDoc("c0020", "Merge item", "other", "auto", "normal"), "raft: \n", "raft: R0020\n", 1),
		".trackers/z-nile/issues/active/c0020/check.sh":           validCheck,
	}
	repo, wt, _ := seedFixtureRepo(t, sampleProfilesTOML, false, extra)
	_ = os.Chmod(filepath.Join(repo, "z-nile/check.sh"), 0o755)
	gitMust(t, repo, "update-index", "--chmod=+x", "z-nile/check.sh")
	gitMust(t, repo, "commit", "-q", "-m", "chmod check.sh")
	gitMust(t, repo, "push", "-q", "origin", "main")
	gitMust(t, wt, "fetch", "-q", "origin", "main")
	gitMust(t, wt, "merge", "-q", "--ff-only", "origin/main")

	gitMust(t, repo, "branch", "R0020/1/c0020", "origin/main")
	gitMust(t, repo, "checkout", "-q", "R0020/1/c0020")
	writeFile(t, repo, "c0020.txt", "done\n")
	gitMust(t, repo, "add", "c0020.txt")
	gitMust(t, repo, "commit", "-q", "-m", "c0020: Merge item")
	c20sha := gitMust(t, repo, "rev-parse", "HEAD")
	traceText := strings.Join([]string{
		"# Trace: R0020",
		"",
		"Commit: " + c20sha,
		"",
		"## Claims",
		"",
		"| claim | design | test | code |",
		"|---|---|---|---|",
		"| c0020:P1: Problem text. | .trackers/z-nile/issues/active/c0020/c0020.md:20 | .trackers/z-nile/issues/active/c0020/check.sh:3 | c0020.txt:1 |",
		"| c0020:S1: Solution text. | .trackers/z-nile/issues/active/c0020/c0020.md:23 | .trackers/z-nile/issues/active/c0020/check.sh:3 | c0020.txt:1 |",
		"| c0020:AC1: works | .trackers/z-nile/issues/active/c0020/c0020.md:41 | .trackers/z-nile/issues/active/c0020/check.sh:3 | c0020.txt:1 |",
		"",
		"## Source files",
		"",
		"| file | claims |",
		"|---|---|",
		"| c0020.txt | c0020:P1, c0020:S1, c0020:AC1 |",
		"",
	}, "\n")
	writeFile(t, repo, ".trackers/z-nile/rafts/active/R0020/trace.md", traceText)
	gitMust(t, repo, "add", ".trackers/z-nile/rafts/active/R0020/trace.md")
	gitMust(t, repo, "commit", "-q", "-m", "R0020: record trace")
	gitMust(t, repo, "push", "-q", "origin", "R0020/1/c0020")
	gitMust(t, repo, "checkout", "-q", "main")
	r20wt := filepath.Join(filepath.Dir(repo), "r20wt")
	gitMust(t, repo, "worktree", "add", "-q", r20wt, "R0020/1/c0020")
	// Stage R0020 once so merge.who check runs past the stage step.
	if c, o, e := runCmd(t, r20wt, baseEnv(nil), zn, "done", "R0020", "--stage"); c != 0 {
		t.Fatalf("zn done R0020 --stage failed (%d): %s\n%s", c, o, e)
	}

	code, workOut, workErr := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "fast"}), zn, "work")
	if code != 0 {
		t.Fatalf("zn work failed (%d): %s\n%s", code, workOut, workErr)
	}
	foundLine := false
	for _, line := range strings.Split(workOut, "\n") {
		if strings.TrimSpace(line) == "Work profile: fast" {
			foundLine = true
			break
		}
	}
	if !foundLine {
		t.Fatalf("zn work with ZN_WORK_PROFILE=fast missing 'Work profile: fast' line:\n%s", workOut)
	}

	// 1. review_rounds: 1, 3, and 0.
	if c, out, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "fast"}), zn, "rounds", "c0010", "--kind", "design"); c != 0 {
		t.Fatalf("zn rounds (fast) failed (%d): %s\n%s", c, out, errS)
	} else if !strings.Contains(out, "at most 1") {
		t.Errorf("zn rounds with fast (review_rounds=1) should report 'at most 1', got: %q", out)
	}
	if c, out, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "full"}), zn, "rounds", "c0010", "--kind", "design"); c != 0 {
		t.Fatalf("zn rounds (full) failed (%d): %s\n%s", c, out, errS)
	} else if !strings.Contains(out, "at most 3") {
		t.Errorf("zn rounds with full (review_rounds=3) should report 'at most 3', got: %q", out)
	}
	if c, out, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "zero"}), zn, "rounds", "c0010", "--kind", "design"); c != 0 {
		t.Fatalf("zn rounds (zero) failed (%d): %s\n%s", c, out, errS)
	} else if strings.Contains(out, "run design review round 1") {
		t.Errorf("zn rounds with zero (review_rounds=0) must settle instead of requesting round 1, got: %q", out)
	}

	// 2. raft_required: full (true) emits "new raft", fast (false) skips clustering and emits ready.
	if c, out, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "full"}), zn, "work", "next", "stewardship"); c != 0 {
		t.Fatalf("zn work next (full) failed (%d): %s\n%s", c, out, errS)
	} else if !strings.Contains(out, "new raft") {
		t.Errorf("zn work next with full (raft_required=true) should emit 'new raft', got:\n%s", out)
	}
	if c, out, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "fast"}), zn, "work", "next", "stewardship"); c != 0 {
		t.Fatalf("zn work next (fast) failed (%d): %s\n%s", c, out, errS)
	} else if strings.Contains(out, "z-raft") || strings.Contains(out, "new raft") || !strings.Contains(out, "ready") {
		t.Errorf("zn work next with fast (raft_required=false) should skip z-raft and emit ready, got:\n%s", out)
	}

	// 3. unapproved_guesses: full (false) blocks/waits on guessed ticket, relaxed (true) unblocks it; agent approve always refused.
	if c, out, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "full"}), zn, "ready", "c0013"); c == 0 {
		// Ready may succeed before done; check work next c0013 wait vs ready.
		_ = out
		_ = errS
	}
	if c, outFull, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "full"}), zn, "work", "next", "c0013"); c != 0 {
		t.Fatalf("zn work next c0013 (full) failed (%d): %s\n%s", c, outFull, errS)
	} else if !strings.Contains(outFull, "approve") && !strings.Contains(outFull, "wait") {
		t.Errorf("zn work next c0013 with full (unapproved_guesses=false) should wait/ask approve, got:\n%s", outFull)
	}
	if c, outRelaxed, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "relaxed"}), zn, "work", "next", "c0013"); c != 0 {
		t.Fatalf("zn work next c0013 (relaxed) failed (%d): %s\n%s", c, outRelaxed, errS)
	} else if strings.Contains(outRelaxed, "waits for") || strings.Contains(outRelaxed, "./zn approve") {
		t.Errorf("zn work next c0013 with relaxed (unapproved_guesses=true) should unblock guessed ticket, got:\n%s", outRelaxed)
	}
	if appCode, _, _ := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "relaxed", "ZN_DISPATCH": "1"}), zn, "approve", "c0010"); appCode == 0 {
		t.Fatalf("ZN_DISPATCH=1 ZN_WORK_PROFILE=relaxed zn approve c0010 succeeded; must remain refused")
	}

	// 4. merge: under ZN_DISPATCH=1, fast (who=dispatch) emits wait while relaxed (who=agent, when=green) emits done.
	if c, out, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "fast", "ZN_DISPATCH": "1"}), zn, "work", "next", "R0020"); c != 0 {
		t.Fatalf("zn work next R0020 (fast, dispatch) failed (%d): %s\n%s", c, out, errS)
	} else if !strings.Contains(out, ": wait") {
		t.Errorf("zn work next R0020 with fast (merge.who=dispatch) under ZN_DISPATCH=1 should emit wait, got:\n%s", out)
	}
	if c, out, errS := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "relaxed", "ZN_DISPATCH": "1"}), zn, "work", "next", "R0020"); c != 0 {
		t.Fatalf("zn work next R0020 (relaxed, dispatch) failed (%d): %s\n%s", c, out, errS)
	} else if !strings.Contains(out, ": done") {
		t.Errorf("zn work next R0020 with relaxed (merge.who=agent, when=green) under ZN_DISPATCH=1 should emit done, got:\n%s", out)
	}

	// 5. gate: recording z-nile/check.sh stub on origin/main verifies zn land runs --static under full vs --full under landfull.
	gateLog := filepath.Join(t.TempDir(), "gate.log")
	gateStub := fmt.Sprintf("#!/usr/bin/env bash\necho \"$*\" >> %q\nexit 0\n", gateLog)
	writeFile(t, repo, "z-nile/check.sh", gateStub)
	_ = os.Chmod(filepath.Join(repo, "z-nile/check.sh"), 0o755)
	gitMust(t, repo, "add", "z-nile/check.sh")
	gitMust(t, repo, "commit", "-q", "-m", "add recording gate stub")
	gitMust(t, repo, "push", "-q", "origin", "main")
	gitMust(t, wt, "fetch", "-q", "origin", "main")
	gitMust(t, wt, "checkout", "-q", "-b", "capture-gate", "origin/main")
	writeFile(t, wt, ".trackers/z-nile/issues/c0010/c0010.md", strings.Replace(
		func() string {
			b, _ := os.ReadFile(filepath.Join(wt, ".trackers/z-nile/issues/c0010/c0010.md"))
			return string(b)
		}(),
		"Problem text.", "Problem text updated.", 1,
	))
	gitMust(t, wt, "add", ".trackers/z-nile/issues/c0010/c0010.md")
	gitMust(t, wt, "commit", "-q", "-m", "tracker: new c0010 gate probe")
	if c, o, e := runCmd(t, wt, baseEnv(map[string]string{"ZN_WORK_PROFILE": "full"}), zn, "land", "-m", "tracker: new c0010 gate probe"); c != 0 {
		t.Fatalf("zn land (full/static) failed (%d): %s\n%s", c, o, e)
	}
	rawStatic, _ := os.ReadFile(gateLog)
	if !strings.Contains(string(rawStatic), "--static") {
		t.Errorf("zn land under full (gate.land=static) did not invoke --static, log=%q", string(rawStatic))
	}
	_ = os.Remove(gateLog)
	gitMust(t, wt, "fetch", "-q", "origin", "main")
	gitMust(t, wt, "checkout", "-q", "-b", "capture-gate-full", "origin/main")
	writeFile(t, wt, ".trackers/z-nile/issues/c0010/c0010.md", strings.Replace(
		func() string {
			b, _ := os.ReadFile(filepath.Join(wt, ".trackers/z-nile/issues/c0010/c0010.md"))
			return string(b)
		}(),
		"Problem text updated.", "Problem text updated twice.", 1,
	))
	gitMust(t, wt, "add", ".trackers/z-nile/issues/c0010/c0010.md")
	gitMust(t, wt, "commit", "-q", "-m", "tracker: new c0010 gate full probe")
	if c, o, e := runCmd(t, wt, baseEnv(map[string]string{"ZN_WORK_PROFILE": "landfull"}), zn, "land", "-m", "tracker: new c0010 gate full probe"); c != 0 {
		t.Fatalf("zn land (landfull/full) failed (%d): %s\n%s", c, o, e)
	}
	rawFull, _ := os.ReadFile(gateLog)
	if !strings.Contains(string(rawFull), "--full") {
		t.Errorf("zn land under landfull (gate.land=full) did not invoke --full, log=%q", string(rawFull))
	}
}

func TestC0433AC5_ProvenanceAndSpendCarryProfile(t *testing.T) {
	zn := znBinary(t)
	extra := map[string]string{
		".trackers/z-nile/rafts/active/R0010/R0010.md":  "---\nid: R0010\ntype: chore\ntitle: Fixture raft\nslug: fixture-raft\nissues: [c0010]\ndepends_on: []\ntributary: stewardship\ndesign: ready\ncreated: 2026-11-21\nstatus: active-red-blue-green\n---\n\n# R0010: Fixture raft\n",
		".trackers/z-nile/issues/active/c0010/c0010.md": "---\nid: c0010\ntype: chore\ntitle: Fixture chore\nslug: fixture-chore\nraft: R0010\ndepends_on: []\ntributary: stewardship\nemergent: false\ndesign: ready\nrisk: normal\ncreated: 2026-11-21\nidea: challenged\nstatus: active-red-blue-green\n---\n\n# c0010: Fixture chore\n\n## Problem\nProblem text.\n\n## Solution\nSolution text.\n",
		".trackers/z-nile/issues/active/c0010/check.sh": "#!/usr/bin/env bash\nexit 0\n",
		".trackers/z-nile/issues/c0011/c0011.md":        "---\nid: c0011\ntype: chore\ntitle: Fixture backlog chore\nslug: fixture-backlog-chore\nraft: \ndepends_on: []\ntributary: stewardship\nemergent: false\ndesign: draft\nrisk: normal\ncreated: 2026-11-21\nidea: challenged\nstatus: new-red-blue-green\n---\n\n# c0011: Fixture backlog chore\n\n## Problem\nProblem text.\n\n## Solution\nSolution text.\n",
	}
	repo, wt, _ := seedFixtureRepo(t, sampleProfilesTOML, false, extra)
	gitMust(t, repo, "rm", "-rf", "-q", ".trackers/z-nile/issues/c0010")
	gitMust(t, repo, "commit", "-q", "-m", "drop backlog copy")
	gitMust(t, repo, "push", "-q", "origin", "HEAD:main")
	gitMust(t, wt, "fetch", "-q", "origin", "main")
	gitMust(t, wt, "checkout", "-q", "-b", "R0010/1/c0010", "origin/main")
	gitMust(t, wt, "push", "-q", "-u", "origin", "R0010/1/c0010")
	env := baseEnv(map[string]string{"ZN_WORK_PROFILE": "fast"})

	code, out, errS := runCmd(t, wt, env, zn, "provenance", "record", "c0010", "unblocked", "--actor", "human:fixture")
	if code != 0 {
		t.Fatalf("zn provenance record failed (%d): %s\n%s", code, out, errS)
	}
	provRaw, err := os.ReadFile(filepath.Join(wt, ".trackers/z-nile/issues/active/c0010/provenance.md"))
	if err != nil {
		t.Fatalf("read provenance.md: %v", err)
	}
	if !strings.Contains(string(provRaw), "profile=fast") {
		t.Fatalf("provenance.md missing profile=fast:\n%s", string(provRaw))
	}
	if auditCode, auditOut, auditErr := runCmd(t, wt, env, zn, "audit"); auditCode != 0 {
		t.Fatalf("zn audit failed after profiled provenance row (%d): %s\n%s", auditCode, auditOut, auditErr)
	}

	if recCode, recOut, recErr := runCmd(t, wt, env, zn, "record", "--phase", "prep", "--subject", "design", "--wall", "2.0", "--cpu", "0.4"); recCode != 0 {
		t.Fatalf("zn record failed (%d): %s\n%s", recCode, recOut, recErr)
	}
	if spendCode, spendOut, spendErr := runCmd(t, wt, env, zn, "spend", "c0011", "--phase", "prep", "--note", "design"); spendCode != 0 {
		t.Fatalf("zn spend failed (%d): %s\n%s", spendCode, spendOut, spendErr)
	}

	// Real `zn spend` writes to refs/zn/state/spend.
	listed := gitMust(t, wt, "ls-tree", "--name-only", "refs/zn/state/spend:items/c0011")
	files := strings.Fields(listed)
	if len(files) == 0 {
		t.Fatalf("expected spend TSV under refs/zn/state/spend:items/c0011")
	}
	tsvRaw := gitMust(t, wt, "show", "refs/zn/state/spend:items/c0011/"+files[0])
	lines := strings.Split(strings.TrimSpace(tsvRaw), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected header + data row in refs/zn/state/spend TSV:\n%s", tsvRaw)
	}
	hdrCols := strings.Split(lines[0], "\t")
	if len(hdrCols) != 13 || hdrCols[12] != "work_profile" {
		t.Fatalf("expected 13-col header ending in work_profile on bus, got %q", lines[0])
	}
	lastCols := strings.Split(lines[len(lines)-1], "\t")
	if len(lastCols) != 13 || lastCols[12] != "fast" {
		t.Fatalf("expected last bus spend row 13th col == fast, got %q", lines[len(lines)-1])
	}

	// Real `zn commit` on active layer branch writes spend.d/*.tsv and leaves commit message free of profile metadata.
	writeFile(t, wt, "dummy.txt", "hello\n")
	if c, o, e := runCmd(t, wt, env, zn, "record", "--phase", "build", "--subject", "touch dummy", "--wall", "1.0", "--cpu", "0.2"); c != 0 {
		t.Fatalf("zn record (build) failed (%d): %s\n%s", c, o, e)
	}
	if c, o, e := runCmd(t, wt, env, zn, "commit", "-m", "c0010: touch dummy", "--issue", "c0010"); c != 0 {
		t.Fatalf("zn commit failed (%d): %s\n%s", c, o, e)
	}
	msg := gitMust(t, wt, "log", "-1", "--format=%B")
	if strings.Contains(msg, "profile=") || strings.Contains(msg, "Profile:") {
		t.Fatalf("commit message leaked profile metadata:\n%s", msg)
	}
	spendDir := filepath.Join(wt, ".trackers/z-nile/issues/active/c0010/spend.d")
	entries, err := os.ReadDir(spendDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected spend.d/*.tsv under %s (err=%v, entries=%d)", spendDir, err, len(entries))
	}
	diskTSV, err := os.ReadFile(filepath.Join(spendDir, entries[0].Name()))
	if err != nil {
		t.Fatalf("read spend.d TSV: %v", err)
	}
	dLines := strings.Split(strings.TrimSpace(string(diskTSV)), "\n")
	if len(dLines) < 2 {
		t.Fatalf("expected header + data row in spend.d TSV:\n%s", string(diskTSV))
	}
	dHdr := strings.Split(dLines[0], "\t")
	if len(dHdr) != 13 || dHdr[12] != "work_profile" {
		t.Fatalf("expected 13-col header ending in work_profile in spend.d, got %q", dLines[0])
	}
	dLast := strings.Split(dLines[len(dLines)-1], "\t")
	if len(dLast) != 13 || dLast[12] != "fast" {
		t.Fatalf("expected last spend.d row 13th col == fast, got %q", dLines[len(dLines)-1])
	}

	if c, o, e := runCmd(t, wt, env, zn, "metrics", "--include-active"); c != 0 {
		t.Fatalf("zn metrics --include-active failed (%d): %s\n%s", c, o, e)
	} else if !strings.Contains(o, "Cost by work profile") || !strings.Contains(o, "| fast |") {
		t.Fatalf("zn metrics --include-active missing fast row under Cost by work profile:\n%s", o)
	}
}

func TestC0433AC6_ReviewAndPRBodyCarryProfile(t *testing.T) {
	zn := znBinary(t)
	top := os.Getenv("C0433_TOP")
	if top == "" {
		t.Fatal("C0433_TOP is not set")
	}
	for _, rel := range []string{"z-nile/skills/zz-review/SKILL.md", "z-nile/skills/zz-rules/SKILL.md"} {
		raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if !strings.Contains(string(raw), "Profile:") {
			t.Errorf("%s should document stamping 'Profile:' when ZN_WORK_PROFILE is set", rel)
		}
	}

	extra := map[string]string{
		".trackers/z-nile/rafts/active/R0010/R0010.md": strings.Join([]string{
			"---",
			"id: R0010",
			"type: chore",
			"title: Fixture raft",
			"slug: fixture-raft",
			"issues: [c0010]",
			"depends_on: []",
			"tributary: stewardship",
			"design: ready",
			"created: 2026-11-21",
			"status: active-red-blue-green",
			"---",
			"",
			"# R0010: Fixture raft",
			"",
		}, "\n"),
		".trackers/z-nile/issues/active/c0010/c0010.md": strings.Join([]string{
			"---",
			"id: c0010",
			"type: chore",
			"title: Fixture chore",
			"slug: fixture-chore",
			"raft: R0010",
			"depends_on: []",
			"tributary: stewardship",
			"emergent: false",
			"design: ready",
			"risk: normal",
			"created: 2026-11-21",
			"idea: challenged",
			"status: active-red-blue-green",
			"---",
			"",
			"# c0010: Fixture chore",
			"",
			"## Problem",
			"Problem text.",
			"",
			"## Solution",
			"Solution text.",
			"",
			"## Steelman",
			"Premise: none found",
			"",
		}, "\n"),
		".trackers/z-nile/issues/active/c0010/check.sh": "#!/usr/bin/env bash\nexit 0\n",
		".trackers/z-nile/issues/c0011/c0011.md":        "---\nid: c0011\ntype: chore\ntitle: Fixture backlog chore\nslug: fixture-backlog-chore\nraft: \ndepends_on: []\ntributary: stewardship\nemergent: false\ndesign: draft\nrisk: normal\ncreated: 2026-11-21\nidea: challenged\nstatus: new-red-blue-green\n---\n\n# c0011: Fixture backlog chore\n\n## Problem\nProblem text.\n\n## Solution\nSolution text.\n",
	}

	runStartWithStub := func(profile string) (createBody, editBody string) {
		_, wt, _ := seedFixtureRepo(t, sampleProfilesTOML, true, extra)
		gitMust(t, wt, "rm", "-rf", "-q", ".trackers/z-nile/issues/c0010")
		gitMust(t, wt, "commit", "-q", "-m", "drop backlog copy")
		gitMust(t, wt, "push", "-q", "origin", "HEAD:main")
		gitMust(t, wt, "fetch", "-q", "origin", "main")

		fakeBin := t.TempDir()
		createFile := filepath.Join(fakeBin, "pr-create.txt")
		stateFile := filepath.Join(fakeBin, "pr-body.txt")
		editFile := filepath.Join(fakeBin, "pr-edit.txt")
		ghStub := fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail
create=%q
state=%q
edit=%q
if [[ "$1" == "pr" && "$2" == "create" ]]; then
  while [[ $# -gt 0 ]]; do
    if [[ "$1" == "--body" ]]; then
      printf '%%s' "$2" > "$create"
      printf '%%s' "$2" > "$state"
      shift 2
    else
      shift
    fi
  done
  echo 'https://github.com/example/repo/pull/1'
  exit 0
fi
if [[ "$1" == "pr" && "$2" == "list" ]]; then
  if [[ -f "$state" ]]; then
    if [[ "$*" == *"url"* ]]; then
      echo 'https://github.com/example/repo/pull/1'
    elif [[ "$*" == *"body"* ]]; then
      python3 -c 'import json,sys; print(json.dumps([{"number":1,"body":open(sys.argv[1]).read()}]))' "$state"
    else
      echo '1'
    fi
  fi
  exit 0
fi
if [[ "$1" == "pr" && "$2" == "edit" ]]; then
  cat > "$edit"
  cp "$edit" "$state"
  exit 0
fi
exit 0
`, createFile, stateFile, editFile)
		if err := os.WriteFile(filepath.Join(fakeBin, "gh"), []byte(ghStub), 0o755); err != nil {
			t.Fatalf("write fake gh: %v", err)
		}
		envMap := map[string]string{"PATH": fakeBin + string(os.PathListSeparator) + cleanTestPath()}
		if profile != "" {
			envMap["ZN_WORK_PROFILE"] = profile
		}
		code, out, errS := runCmd(t, wt, baseEnv(envMap), zn, "start", "R0010")
		if code != 0 {
			t.Fatalf("zn start R0010 (profile=%q) failed (%d): %s\n%s", profile, code, out, errS)
		}
		cRaw, _ := os.ReadFile(createFile)
		eRaw, _ := os.ReadFile(editFile)
		return string(cRaw), string(eRaw)
	}

	fastCreate, fastEdit := runStartWithStub("fast")
	if !strings.Contains(fastCreate, "Profile: fast") {
		t.Fatalf("gh pr create body missing 'Profile: fast':\n%s", fastCreate)
	}
	if !strings.Contains(fastEdit, "Profile: fast") {
		t.Fatalf("gh pr edit refresh erased 'Profile: fast':\n%s", fastEdit)
	}

	unsetCreate, unsetEdit := runStartWithStub("")
	if strings.Contains(unsetCreate, "Profile:") || strings.Contains(unsetEdit, "Profile:") {
		t.Fatalf("unset ZN_WORK_PROFILE wrote Profile: line:\ncreate=%s\nedit=%s", unsetCreate, unsetEdit)
	}

	// Runtime review-file stamping check via `zn idea` with a fake claude stub inside .cache/fake-bin.
	runIdeaWithStub := func(profile string) string {
		_, wt, _ := seedFixtureRepo(t, sampleProfilesTOML, false, nil)
		fakeDir := filepath.Join(wt, ".cache", "fake-bin")
		if err := os.MkdirAll(fakeDir, 0o755); err != nil {
			t.Fatalf("mkdir fake-bin: %v", err)
		}
		countFile := filepath.Join(fakeDir, "count")
		claudeStub := fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail
cf=%q
n=0
[[ -f "$cf" ]] && n=$(cat "$cf")
n=$((n + 1))
echo "$n" > "$cf"
if [[ "$n" -eq 1 ]]; then
  cat << 'EOF'
{"type":"result","subtype":"success","is_error":false,"result":"## Problem\n- The gate is slow.\n\n## Solution\n- Make the gate fast.\n\n## Non-goals\n- A new gate.\n","usage":{"input_tokens":5,"output_tokens":5}}
EOF
else
  cat << 'EOF'
{"type":"result","subtype":"success","is_error":false,"result":"## Findings\nnone\n\n## Verdict\napprove\n","usage":{"input_tokens":5,"output_tokens":5}}
EOF
fi
`, countFile)
		if err := os.WriteFile(filepath.Join(fakeDir, "claude"), []byte(claudeStub), 0o755); err != nil {
			t.Fatalf("write fake claude: %v", err)
		}
		envMap := map[string]string{"PATH": fakeDir + string(os.PathListSeparator) + cleanTestPath()}
		if profile != "" {
			envMap["ZN_WORK_PROFILE"] = profile
		}
		code, out, errS := runCmd(t, wt, baseEnv(envMap), zn, "idea", "c0010", "--text", "fixture idea", "--cli", "claude")
		if code != 0 {
			t.Fatalf("zn idea (profile=%q) failed (%d): %s\n%s", profile, code, out, errS)
		}
		revRaw, err := os.ReadFile(filepath.Join(wt, ".trackers/z-nile/issues/c0010/idea-review-001.md"))
		if err != nil {
			t.Fatalf("read idea-review-001.md (profile=%q): %v", profile, err)
		}
		return string(revRaw)
	}
	fastRev := runIdeaWithStub("fast")
	if !strings.Contains(fastRev, "Profile: fast") {
		t.Fatalf("filed idea-review-001.md missing 'Profile: fast':\n%s", fastRev)
	}
	unsetRev := runIdeaWithStub("")
	if strings.Contains(unsetRev, "Profile:") {
		t.Fatalf("unset profile wrote Profile: line into idea-review-001.md:\n%s", unsetRev)
	}
}

func TestC0433AC7_MetricsSeparatesProfiledAndUnprofiled(t *testing.T) {
	zn := znBinary(t)
	issueDoc := func(id, typ, title, created, fixes string) string {
		lines := []string{
			"---",
			"id: " + id,
			"type: " + typ,
			"title: " + title,
			"slug: " + id,
			"raft: ",
			"depends_on: []",
			"tributary: stewardship",
			"emergent: false",
			"design: ready",
			"risk: normal",
			"created: " + created,
			"status: done-a-b-c",
		}
		if fixes != "" {
			lines = append(lines, "fixes: ["+fixes+"]")
		}
		lines = append(lines, "---", "", "# "+id+": "+title, "")
		return strings.Join(lines, "\n")
	}
	extra := map[string]string{
		".trackers/z-nile/issues/done/f0001/f0001.md": issueDoc("f0001", "feature", "Unprofiled feature", "2026-11-22", ""),
		".trackers/z-nile/issues/done/f0001/spend.d/w.tsv": "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n" +
			"2026-11-22 10:00\tbuild f0001\t100\t10\tbuild\t1000\tm1\t10.000\t1.000\t10.000\t\ttest\n",
		".trackers/z-nile/issues/done/f0002/f0002.md": issueDoc("f0002", "feature", "Fast feature", "2026-11-22", ""),
		".trackers/z-nile/issues/done/f0002/spend.d/w.tsv": "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\twork_profile\n" +
			"2026-11-22 11:00\tbuild f0002\t200\t20\tbuild\t2000\tm1\t20.000\t2.000\t20.000\t\ttest\tfast\n",
		".trackers/z-nile/issues/done/d0003/d0003.md": issueDoc("d0003", "defect", "Fast defect", "2099-01-01", "f0002"),
		".trackers/z-nile/issues/done/d0003/spend.d/w.tsv": "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\twork_profile\n" +
			"2026-11-22 12:00\tfix d0003\t50\t5\tbuild\t500\tm1\t5.000\t0.500\t5.000\t\ttest\tfast\n",
	}
	repo, _, _ := seedFixtureRepo(t, sampleProfilesTOML, false, extra)
	code, out, errS := runCmd(t, repo, baseEnv(nil), zn, "metrics")
	if code != 0 {
		t.Fatalf("zn metrics failed (%d): %s\n%s", code, out, errS)
	}
	for _, want := range []string{"Cost by work profile", "Rework by work profile", "| none |", "| fast |"} {
		if !strings.Contains(out, want) {
			t.Errorf("zn metrics output missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "| feature | 1 | 100 |") {
		t.Errorf("zn metrics headline Totals by type should count only unprofiled feature (1, 100):\n%s", out)
	}
	if strings.Contains(out, "| feature | 2 |") {
		t.Errorf("zn metrics mixed profiled feature into unprofiled Totals by type:\n%s", out)
	}
	headlineIdx := strings.Index(out, "Rework = shipped defects /")
	reworkIdx := strings.Index(out, "Rework by work profile")
	if headlineIdx < 0 || reworkIdx < 0 || reworkIdx <= headlineIdx {
		t.Fatalf("missing headline Rework = or Rework by work profile section:\n%s", out)
	}
	headlineSec := out[headlineIdx:reworkIdx]
	if !strings.Contains(headlineSec, "by lines added:  0.0%") || !strings.Contains(headlineSec, "by issues:       0.0%") {
		t.Errorf("headline Rework = should exclude fast defect/feature (0.0%% by lines and issues):\n%s", headlineSec)
	}
	reworkSec := out[reworkIdx:]
	if !strings.Contains(reworkSec, "20.0%") || !strings.Contains(reworkSec, "50.0%") {
		t.Errorf("Rework by work profile should report 20.0%% by lines and 50.0%% by issues for fast:\n%s", reworkSec)
	}
}

func TestC0433AC8_BoardInvarianceAndNonLeak(t *testing.T) {
	zn := znBinary(t)
	extra := map[string]string{
		".trackers/z-nile/issues/c0010/provenance.md": "# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-11-22 10:00 | unblocked | human:fixture | raft=R0010; profile=fast |\n",
	}
	repo, _, _ := seedFixtureRepo(t, sampleProfilesTOML, false, extra)
	outDir := t.TempDir()
	outUnset := filepath.Join(outDir, "unset.html")
	outFast := filepath.Join(outDir, "fast.html")

	if c, o, e := runCmd(t, repo, baseEnv(nil), zn, "board", "-O", "--out", outUnset); c != 0 {
		t.Fatalf("zn board (unset) failed (%d): %s\n%s", c, o, e)
	}
	if c, o, e := runCmd(t, repo, baseEnv(map[string]string{"ZN_WORK_PROFILE": "fast"}), zn, "board", "-O", "--out", outFast); c != 0 {
		t.Fatalf("zn board (fast) failed (%d): %s\n%s", c, o, e)
	}
	rawA, err := os.ReadFile(outUnset)
	if err != nil {
		t.Fatalf("read unset board: %v", err)
	}
	rawB, err := os.ReadFile(outFast)
	if err != nil {
		t.Fatalf("read fast board: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("board output differs between ZN_WORK_PROFILE unset and fast")
	}
	if strings.Contains(string(rawA), "profile=fast") || strings.Contains(string(rawA), "work_profile") {
		t.Fatalf("board output leaked profile metadata")
	}
}
