package c0394_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func znRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	cmd := exec.Command(realGit(t), "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func cleanPath(p string) string {
	parts := filepath.SplitList(p)
	out := make([]string, 0, len(parts))
	for _, d := range parts {
		norm := filepath.ToSlash(filepath.Clean(d))
		if norm == "z-nile/bin" || strings.HasSuffix(norm, "/z-nile/bin") {
			continue
		}
		out = append(out, d)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func realGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, d := range filepath.SplitList(cleanPath(os.Getenv("PATH"))) {
		cand := filepath.Join(d, "git")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("git not found on cleaned PATH")
	return ""
}

func fixtureEnv(home string, extra ...string) []string {
	drop := map[string]bool{
		"ZN_TOP":                      true,
		"ZN_CWD":                      true,
		"ZN_LAUNCHER_TOP":             true,
		"ZN_GO_BIN":                   true,
		"ZN_PREBUILT_ZN":              true,
		"ZN_LIVE":                     true,
		"ZN_LIVE_DIR":                 true,
		"ZN_LIVE_ROOT":                true,
		"ZN_LIVE_BIN":                 true,
		"ZN_REAL_GIT":                 true,
		"ZN_REAL_GH":                  true,
		"ZN_STAGE_DIR":                true,
		"ZN_STAGE_ROOT":               true,
		"ZN_DISPATCH":                 true,
		"ZN_DISPATCH_DIR":             true,
		"ZN_DISPATCH_HOME":            true,
		"ZN_DISPATCH_CLI":             true,
		"ZN_PUBLISH_BROKER":           true,
		"ZN_PUBLISH_TOKEN":            true,
		"ZN_AGENT_GH_TOKEN":           true,
		"ZN_APPROVE_SESSION":          true,
		"ZN_APPROVE_RUN":              true,
		"ZN_HEADLESS":                 true,
		"ZN_CLI":                      true,
		"PICKMAN_PUBLISH":             true,
		"CLAUDECODE":                  true,
		"AI_AGENT":                    true,
		"CLAUDE_CODE_SESSION_ID":      true,
		"CURSOR_AGENT":                true,
		"GROK_SESSION_ID":             true,
		"KIMI_SESSION_ID":             true,
		"KIMI_CODE_SESSION_ID":        true,
		"ANTIGRAVITY_AGENT":           true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"ANTIGRAVITY_SOURCE_METADATA": true,
		"GIT_CONFIG_GLOBAL":           true,
		"GIT_CONFIG_SYSTEM":           true,
		"GIT_CONFIG_NOSYSTEM":         true,
		"GIT_CONFIG_COUNT":            true,
		"GIT_DIR":                     true,
		"GIT_WORK_TREE":               true,
		"GIT_INDEX_FILE":              true,
		"GIT_COMMON_DIR":              true,
		"GIT_CEILING_DIRECTORIES":     true,
		"HOME":                        true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra)+10)
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || drop[k] || strings.HasPrefix(k, "GIT_CONFIG_KEY_") || strings.HasPrefix(k, "GIT_CONFIG_VALUE_") {
			continue
		}
		if k == "PATH" {
			out = append(out, "PATH="+cleanPath(v))
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"HOME="+home,
		"ZN_LIVE=off",
		"ZN_TRAIN=off",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"PICKMAN_FENCE_SPECS=1",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
	)
	out = append(out, extra...)
	return out
}

func znBin(t *testing.T) string {
	t.Helper()
	if b := os.Getenv("ZN_GO_BIN"); b != "" {
		return b
	}
	root := znRoot(t)
	cand := filepath.Join(root, ".cache", "bin", "zn")
	if info, err := os.Stat(cand); err == nil && !info.IsDir() {
		return cand
	}
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(root, "z-nile", "go")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}
	return bin
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

type fixture struct {
	t      *testing.T
	root   string
	gitBin string
	origin string
	main   string
	home   string
	stubs  string
	bin    string
	env    []string
}

func newFixture(t *testing.T, extraProjects ...string) *fixture {
	t.Helper()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	main := filepath.Join(base, "main")
	home := filepath.Join(base, "home")
	stubs := filepath.Join(base, "stubs")
	for _, d := range []string{home, stubs} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f := &fixture{
		t:      t,
		root:   znRoot(t),
		gitBin: realGit(t),
		origin: origin,
		main:   main,
		home:   home,
		stubs:  stubs,
		bin:    znBin(t),
		env:    fixtureEnv(home),
	}
	for _, name := range []string{"open", "xdg-open"} {
		p := filepath.Join(stubs, name)
		f.write(stubs, name, "#!/bin/sh\nexit 0\n")
		_ = os.Chmod(p, 0o755)
	}

	f.mustGit(base, "init", "--bare", "-b", "main", origin)
	f.mustGit(base, "clone", "-q", origin, main)
	f.mustGit(main, "checkout", "-B", "main")

	projectsTOML := "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
	for _, p := range extraProjects {
		projectsTOML += fmt.Sprintf("\n[[project]]\nname = %q\nroot = \".trackers/%s\"\n", p, p)
	}
	f.write(main, "z-nile/projects.toml", projectsTOML)
	f.write(main, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\nmutants = \"suspended\"\nlessons_harvest = \"suspended\"\npre_code_approval = \"off\"\n")
	f.write(main, ".trackers/next", "issue 100 alpha-bravo-charlie\nraft 10 delta-echo-foxtrot\n")

	// Minimal gate script for fast deterministic end-to-end landings in isolated fixtures.
	f.write(main, "z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	_ = os.Chmod(filepath.Join(main, "z-nile/check.sh"), 0o755)

	// Copy board template, vendored JS, and fence helpers required by `zn board` and `stateutil.Publishing`.
	for _, rel := range []string{"z-nile/templates/board.html", "z-nile/vendor/marked.umd.js", "z-nile/lib/fence.sh", "z-nile/lib/gitpath.sh"} {
		b, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		f.write(main, rel, string(b))
	}

	f.write(main, "z-nile/templates/issue/doc.md", "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nraft: {{RAFT}}\ndepends_on: []\nemergent: {{EMERGENT}}\ndesign: draft\ncreated: {{DATE}}\nstatus: new-alpha-beta-gamma\n---\n\n# {{ID}}: {{TITLE}}\n\n## Problem\n- problem.\n\n## Non-goals\n- none.\n\n## Solution\n- solution.\n\n## Design\n- design.\n\n## Test plan\n- test.\n\n## Acceptance criteria\n\n### Checked\n- AC1: ok.\n\n## Open to the human\nnone\n")
	f.write(main, "z-nile/templates/issue/check.sh", "#!/usr/bin/env bash\necho 'PASS AC1'\n")
	f.write(main, "z-nile/templates/raft/doc.md", "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nissues: [{{ISSUES}}]\ndepends_on: []\ndesign: draft\ncreated: {{DATE}}\nstatus: new-alpha-beta-gamma\n---\n\n# {{ID}}: {{TITLE}}\n\n## Theme\n- theme.\n\n## Whole-raft design\n- whole.\n\n## Order & dependencies\n- {{ISSUES}}\n\n## Open to the human\nnone\n")
	f.write(main, "z-nile/templates/raft/check.sh", "#!/usr/bin/env bash\necho 'PASS RC0'\n")
	f.write(main, "z-nile/skills/zz-rules/SKILL.md", "---\nname: zz-rules\ndescription: test\n---\n\n# Rules\n")
	f.write(main, "z-nile/skills/zz-rules/lessons/not-worth.md", "---\ntitle: Skip hypothetical polish\nwhen: both\ntags: [not-worth-doing]\ncheck: Is this hypothetical polish?\nfrom: fixture\n---\n\nNot worth doing.\n")

	f.write(main, ".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Base raft\nslug: base-raft\nissues: [c0010]\ndepends_on: []\ndesign: ready\ncreated: 2026-12-01\nstatus: active-one-two-three\nlayers: reviewed\n---\n\n# R0010: Base raft\n\n## Theme\n- base.\n\n## Whole-raft design\n- base.\n\n## Order & dependencies\n- c0010\n\n## Open to the human\nnone\n")
	f.write(main, ".trackers/z-nile/rafts/active/R0010/check.sh", "#!/usr/bin/env bash\necho 'PASS RC0'\n")
	_ = os.Chmod(filepath.Join(main, ".trackers/z-nile/rafts/active/R0010/check.sh"), 0o755)
	f.write(main, ".trackers/z-nile/issues/active/c0010/c0010.md", issueDoc("c0010", "First issue", "R0010", "ready", ""))
	f.write(main, ".trackers/z-nile/issues/active/c0010/check.sh", "#!/usr/bin/env bash\ncheck() { :; }\ncheck \"AC1: ok\" true\necho 'PASS AC1'\n")
	_ = os.Chmod(filepath.Join(main, ".trackers/z-nile/issues/active/c0010/check.sh"), 0o755)

	f.write(main, ".gitignore", ".worktree/\n.cache/\n")
	f.mustGit(main, "config", "user.name", "Fixture")
	f.mustGit(main, "config", "user.email", "fixture@example.invalid")
	f.mustGit(main, "add", "-A")
	f.mustGit(main, "commit", "-q", "-m", "fixture seed")
	f.mustGit(main, "push", "-q", "-u", "origin", "main")
	return f
}

func issueDoc(id, title, raft, design, extraFront string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: %s\nslug: %s\nraft: %s\ndepends_on: []\nemergent: %v\n%sdesign: %s\ncreated: 2026-12-01\nstatus: active-one-two-three\n---\n\n# %s: %s\n\n## Problem\n- problem.\n\n## Non-goals\n- none.\n\n## Solution\n- solution.\n\n## Design\n- design.\n\n## Test plan\n- check.sh :: AC1 -> AC1\n\n## Acceptance criteria\n\n### Checked\n- AC1: ok.\n\n## Open to the human\nnone\n", id, title, strings.ToLower(strings.ReplaceAll(title, " ", "-")), raft, strings.Contains(extraFront, "waits:"), extraFront, design, id, title)
}

func explainerHTML(hash string) string {
	return fmt.Sprintf(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="zn-contract" content="%s"><title>ok</title></head><body><section id="idea"><h2>Idea</h2><p>ok</p></section><section id="before"><h2>Before</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="80" height="20"/></svg></section><section id="changes"><h2>Changes</h2><ul><li>ok</li></ul></section><section id="after"><h2>After</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><circle cx="50" cy="20" r="15"/></svg></section><section id="choices"><h2>Choices</h2><div class="choice"><h3>Choice</h3><ul class="pros"><li>ok</li></ul><ul class="cons"><li>none</li></ul></div></section></body></html>`, hash)
}

func (f *fixture) write(dir, rel, body string) {
	f.t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) run(dir, name string, extraEnv []string, args ...string) (string, string, int) {
	f.t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	env := make([]string, len(f.env), len(f.env)+len(extraEnv))
	copy(env, f.env)
	env = append(env, extraEnv...)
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
			f.t.Fatalf("%s %v: %v", name, args, err)
		}
	}
	return out.String(), errBuf.String(), code
}

func (f *fixture) mustGit(dir string, args ...string) string {
	f.t.Helper()
	out, errOut, code := f.run(dir, f.gitBin, nil, args...)
	if code != 0 {
		f.t.Fatalf("git %v failed (%d): %s%s", args, code, errOut, out)
	}
	return strings.TrimSpace(out)
}

func (f *fixture) zn(dir string, args ...string) (string, string, int) {
	f.t.Helper()
	return f.run(dir, f.bin, nil, args...)
}

func (f *fixture) mustZn(dir string, args ...string) string {
	f.t.Helper()
	out, errOut, code := f.zn(dir, args...)
	if code != 0 {
		f.t.Fatalf("zn %v failed (%d): %s%s", args, code, errOut, out)
	}
	return out
}

func (f *fixture) runPTY(cwd string, extraEnv []string, args ...string) (int, string) {
	f.t.Helper()
	quoted := make([]string, 0, len(args)+1)
	quoted = append(quoted, shellQuote(f.bin))
	for _, a := range args {
		quoted = append(quoted, shellQuote(a))
	}
	script := strings.Join(quoted, " ") + `; printf '\nzn-exit=%d\n' $?`
	cmd := exec.Command("sh", "-c", "yes y | script -q /dev/null sh -c "+shellQuote(script))
	cmd.Dir = cwd
	env := make([]string, 0, len(f.env)+len(extraEnv))
	for _, kv := range f.env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			env = append(env, "PATH="+f.stubs+string(os.PathListSeparator)+v)
			continue
		}
		env = append(env, kv)
	}
	env = append(env, extraEnv...)
	cmd.Env = env
	out, _ := cmd.CombinedOutput()
	text := string(out)
	idx := strings.LastIndex(text, "zn-exit=")
	if idx < 0 {
		f.t.Fatalf("missing zn-exit marker in PTY output for %v:\n%s", args, text)
	}
	code := 1
	fmt.Sscanf(strings.TrimSpace(text[idx+len("zn-exit="):]), "%d", &code)
	return code, text
}

func (f *fixture) raftWorktree() string {
	f.t.Helper()
	return strings.TrimSpace(f.mustZn(f.main, "worktree", "R0010"))
}

func (f *fixture) readOrigin(rel string) string {
	f.t.Helper()
	f.mustGit(f.main, "fetch", "-q", "origin", "main")
	return f.mustGit(f.main, "show", "origin/main:"+rel)
}

func (f *fixture) commitWork(wt, rel, body, msg string) {
	f.t.Helper()
	f.write(wt, rel, body)
	f.mustGit(wt, "add", rel)
	f.mustGit(wt, "commit", "-q", "-m", msg)
}

var contractRe = regexp.MustCompile(`(?m)^contract\s+([0-9a-f]{64})$`)

func (f *fixture) publishAddedDesign(id, found, before string) {
	f.t.Helper()
	f.mustGit(f.main, "fetch", "-q", "origin", "main")
	tmp := f.t.TempDir()
	f.mustGit(tmp, "clone", "-q", f.origin, "repo")
	repo := filepath.Join(tmp, "repo")
	extra := fmt.Sprintf("waits: approval\nfound: %s\nidea: finding\n", found)
	if before != "" {
		extra += fmt.Sprintf("before: %s\n", before)
	}
	f.write(repo, ".trackers/z-nile/issues/active/"+id+"/"+id+".md", issueDoc(id, "Added "+id, "R0010", "ready", extra))
	f.write(repo, ".trackers/z-nile/issues/active/"+id+"/check.sh", "#!/usr/bin/env bash\ncheck() { :; }\ncheck \"AC1: ok\" true\necho 'PASS AC1'\n")
	out, errOut, _ := f.zn(repo, "explain", id)
	m := contractRe.FindStringSubmatch(out + "\n" + errOut)
	if m == nil {
		f.t.Fatalf("could not read contract hash for %s:\n%s\n%s", id, out, errOut)
	}
	f.write(repo, ".trackers/z-nile/issues/active/"+id+"/explainer.html", explainerHTML(m[1]))
	f.mustGit(repo, "add", "-A")
	f.mustGit(repo, "commit", "-q", "-m", "design "+id)
	f.mustGit(repo, "push", "-q", "origin", "main")
	f.mustGit(f.main, "fetch", "-q", "origin", "main")
}

func (f *fixture) approveOnMain(id string) {
	f.t.Helper()
	f.mustGit(f.main, "pull", "-q", "--ff-only", "origin", "main")
	code, out := f.runPTY(f.main, nil, "approve", id)
	if code != 0 {
		f.t.Fatalf("PTY approve %s failed (%d):\n%s", id, code, out)
	}
}

func fillTraceRows(skeleton, claimID, codeFile string) string {
	lines := strings.Split(skeleton, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| ---") || strings.HasPrefix(line, "| claim ") || strings.HasPrefix(line, "| file ") {
			continue
		}
		cells := strings.Split(line, "|")
		first := strings.TrimSpace(cells[1])
		for c := 2; c < len(cells)-1; c++ {
			if strings.TrimSpace(cells[c]) != "" {
				continue
			}
			if strings.Contains(first, ":") {
				id, _, _ := strings.Cut(first, ":")
				if id != "" {
					claimID = id
				}
				switch c {
				case 2:
					cells[c] = " .trackers/z-nile/issues/active/" + claimID + "/" + claimID + ".md:1 "
				case 3:
					cells[c] = " .trackers/z-nile/issues/active/" + claimID + "/check.sh:3 "
				case 4:
					cells[c] = " " + codeFile + ":1 "
				default:
					cells[c] = " " + codeFile + ":1 "
				}
			} else {
				cells[c] = " " + claimID + ":AC1 "
			}
		}
		lines[i] = strings.Join(cells, "|")
	}
	return strings.Join(lines, "\n")
}

func (f *fixture) writeLandingReviewAndTrace(wt string, ids ...string) {
	f.t.Helper()
	round := 1
	raftDir := ".trackers/z-nile/rafts/active/R0010"
	for {
		p := filepath.Join(wt, filepath.FromSlash(raftDir), fmt.Sprintf("final-review-%03d.md", round))
		if _, err := os.Stat(p); err != nil {
			break
		}
		round++
	}
	revFile := fmt.Sprintf("%s/final-review-%03d.md", raftDir, round)
	f.write(wt, revFile, fmt.Sprintf("# Final review %03d: R0010\n\nVerdict: approve\n", round))
	f.mustGit(wt, "add", revFile)
	f.mustGit(wt, "commit", "-q", "-m", fmt.Sprintf("final review %03d", round))
	args := []string{"trace", "R0010"}
	if len(ids) > 0 {
		args = append(args, "--through", ids[len(ids)-1])
	}
	claimID := "c0010"
	if len(ids) > 0 {
		claimID = ids[0]
	}
	traceOut := fillTraceRows(f.mustZn(wt, args...), claimID, claimID+".txt")
	traceFile := raftDir + "/trace.md"
	if round > 1 {
		traceFile = fmt.Sprintf("%s/trace-%03d.md", raftDir, round)
	}
	f.write(wt, traceFile, traceOut)
	f.mustGit(wt, "add", traceFile)
	f.mustGit(wt, "commit", "-q", "-m", "trace")
	f.mustGit(wt, "push", "-q", "origin", "HEAD")
}

func TestAC2_NewIssueRaftWait(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := f.raftWorktree()

	if _, errOut, code := f.zn(wt, "new", "issue", "c", "no-raft", "--wait", "--found", "R0010 c0010 review-001 F1"); code == 0 || !strings.Contains(errOut, "--raft") {
		t.Fatalf("expected --wait without --raft refusal, got code=%d stderr=%q", code, errOut)
	}
	if _, errOut, code := f.zn(wt, "new", "issue", "c", "no-found", "--raft", "R0010", "--wait"); code == 0 || !strings.Contains(errOut, "--found") {
		t.Fatalf("expected --wait without --found refusal, got code=%d stderr=%q", code, errOut)
	}
	if _, errOut, code := f.zn(wt, "new", "issue", "c", "bad-before", "--raft", "R0010", "--wait", "--found", "R0010 c0010 review-001 F1", "--before", "c9999"); code == 0 || !strings.Contains(errOut, "unlanded member") {
		t.Fatalf("expected bad --before refusal, got code=%d stderr=%q", code, errOut)
	}

	out := f.mustZn(wt, "new", "issue", "c", "front-fix", "--raft", "R0010", "--wait", "--found", "R0010 c0010 review-001 F1", "--before", "c0010")
	if !strings.Contains(out, "waits for approval in R0010, before c0010: tell the user") {
		t.Fatalf("missing tell-the-user line in %q", out)
	}
	if status := f.mustGit(wt, "status", "--porcelain"); status != "" {
		t.Fatalf("layer worktree must stay clean after --raft --wait, got:\n%s", status)
	}
	raftDoc := f.readOrigin(".trackers/z-nile/rafts/active/R0010/R0010.md")
	if !strings.Contains(raftDoc, "c0100") {
		t.Fatalf("origin/main raft doc missing added issue c0100:\n%s", raftDoc)
	}
	addedDoc := f.readOrigin(".trackers/z-nile/issues/active/c0100/c0100.md")
	for _, want := range []string{"emergent: true", "waits: approval", "before: c0010", "found: R0010 c0010 review-001 F1", "idea: finding"} {
		if !strings.Contains(addedDoc, want) {
			t.Errorf("added issue doc missing %q:\n%s", want, addedDoc)
		}
	}
}

func TestAC3_OrderBranchAndVisibility(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := f.raftWorktree()
	f.mustZn(wt, "start", "R0010")
	t1Branch := f.mustGit(wt, "branch", "--show-current")
	f.mustZn(wt, "new", "issue", "c", "front-fix", "--raft", "R0010", "--wait", "--found", "R0010 c0010 review-001 F1", "--before", "c0010")
	f.mustZn(wt, "new", "issue", "c", "tail-fix", "--raft", "R0010", "--wait", "--found", "R0010 c0010 layer")

	stackOut := f.mustZn(wt, "stack", "R0010")
	i2, i1, i3 := strings.Index(stackOut, "c0100"), strings.Index(stackOut, "c0010"), strings.Index(stackOut, "c0101")
	if i2 < 0 || i1 < 0 || i3 < 0 || !(i2 < i1 && i1 < i3) {
		t.Fatalf("stack order must be c0100, c0010, c0101; got:\n%s", stackOut)
	}
	if cur := f.mustGit(wt, "branch", "--show-current"); cur != t1Branch {
		t.Fatalf("existing branch changed from %s to %s", t1Branch, cur)
	}
	f.mustGit(f.main, "pull", "-q", "--ff-only", "origin", "main")
	listOut := f.mustZn(f.main, "list", "active")
	if !strings.Contains(listOut, "waits (R0010 c0010 review-001 F1)") {
		t.Fatalf("zn list missing waits/found marker:\n%s", listOut)
	}
	boardPath := filepath.Join(t.TempDir(), "board.html")
	f.mustZn(f.main, "board", "--out", boardPath, "-O")
	boardB, err := os.ReadFile(boardPath)
	if err != nil {
		t.Fatalf("read board output: %v", err)
	}
	boardHTML := string(boardB)
	if !strings.Contains(boardHTML, `"waiting":true`) || !strings.Contains(boardHTML, `"found":"R0010 c0010 review-001 F1"`) {
		t.Fatalf("board HTML missing waiting/found fields for c0100")
	}
	workOut := f.mustZn(f.main, "work", "next", "R0010")
	if !strings.Contains(workOut, "c0100") {
		t.Fatalf("work next on main must surface waiting c0100, got: %q", workOut)
	}
}

func TestAC4_DoneRefusesWaitingFront(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := f.raftWorktree()
	f.mustZn(wt, "start", "R0010")
	f.mustZn(wt, "new", "issue", "c", "front-fix", "--raft", "R0010", "--wait", "--found", "R0010 c0010 review-001 F1", "--before", "c0010")
	f.commitWork(wt, "c0010.txt", "work\n", "c0010 work")
	f.mustZn(wt, "finish", "c0010")
	_, errOut, code := f.zn(wt, "done", "R0010", "--direct")
	if code == 0 || !strings.Contains(errOut, "nothing to land") || !strings.Contains(errOut, "c0100") {
		t.Fatalf("done must refuse when c0100 waits in front, got code=%d stderr=%q", code, errOut)
	}
}

func TestAC5_ApproveInFrontAndSurvivingUpperLayer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := f.raftWorktree()
	f.mustZn(wt, "start", "R0010")
	f.mustZn(wt, "new", "issue", "c", "front-fix", "--raft", "R0010", "--wait", "--found", "R0010 c0010 review-001 F1", "--before", "c0010")
	f.commitWork(wt, "c0010.txt", "work\n", "c0010 work")
	f.mustZn(wt, "finish", "c0010")
	f.publishAddedDesign("c0100", "R0010 c0010 review-001 F1", "c0010")
	f.approveOnMain("c0100")

	f.mustZn(wt, "start", "R0010")
	branch := f.mustGit(wt, "branch", "--show-current")
	if branch != "R0010/2/c0100" {
		t.Fatalf("in-front added issue must open as next free number R0010/2/c0100, got %s", branch)
	}
	f.commitWork(wt, "c0100.txt", "front\n", "c0100 work")
	f.mustZn(wt, "finish", "c0100")
	f.mustZn(wt, "restack", "R0010")

	reentered := strings.TrimSpace(f.mustZn(f.main, "worktree", "R0010"))
	curBranch := f.mustGit(reentered, "branch", "--show-current")
	if curBranch != "R0010/1/c0010" {
		t.Fatalf("worktree re-entry must select last ordered member R0010/1/c0010, got %s", curBranch)
	}
}

func TestAC6_DoneDefaultThroughAndAudit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := f.raftWorktree()
	f.mustZn(wt, "start", "R0010")
	f.mustZn(wt, "new", "issue", "c", "tail-fix", "--raft", "R0010", "--wait", "--found", "R0010 c0010 layer")
	f.commitWork(wt, "c0010.txt", "work\n", "c0010 work")
	f.mustZn(wt, "finish", "c0010")
	f.writeLandingReviewAndTrace(wt, "c0010")

	if _, errOut, code := f.zn(wt, "done", "R0010", "--through", "c0100", "--direct"); code == 0 || !strings.Contains(errOut, "c0100") {
		t.Fatalf("done --through waiting member must fail naming c0100, got code=%d stderr=%q", code, errOut)
	}
	out := f.mustZn(wt, "done", "R0010", "--direct")
	if !strings.Contains(out, "through c0010") || !strings.Contains(out, "c0100") {
		t.Fatalf("done with no --through must land through c0010 and name c0100, got:\n%s", out)
	}
	f.mustGit(f.main, "pull", "-q", "--ff-only", "origin", "main")
	for _, want := range []string{
		".trackers/z-nile/issues/done/c0010",
		".trackers/z-nile/issues/active/c0100",
		".trackers/z-nile/rafts/active/R0010",
	} {
		if _, err := os.Stat(filepath.Join(f.main, filepath.FromSlash(want))); err != nil {
			t.Fatalf("expected %s after partial landing: %v", want, err)
		}
	}
	if outA, errOutA, code := f.zn(f.main, "audit"); code != 0 {
		t.Fatalf("audit failed (%d): %s%s", code, outA, errOutA)
	}
}

func TestAC7_WorkNextWait(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := f.raftWorktree()
	f.mustZn(wt, "new", "issue", "c", "front-fix", "--raft", "R0010", "--wait", "--found", "R0010 c0010 review-001 F1", "--before", "c0010")
	f.mustGit(f.main, "pull", "-q", "--ff-only", "origin", "main")
	out := f.mustZn(f.main, "work", "next", "R0010")
	for _, want := range []string{"wait", "./zn approve c0100", "./zn reject c0100"} {
		if !strings.Contains(out, want) {
			t.Errorf("work next output missing %q: %q", want, out)
		}
	}
}

func TestAC8_ApproveLastAndLandWhole(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := f.raftWorktree()
	f.mustZn(wt, "start", "R0010")
	f.mustZn(wt, "new", "issue", "c", "tail-fix", "--raft", "R0010", "--wait", "--found", "R0010 c0010 layer")
	f.commitWork(wt, "c0010.txt", "work\n", "c0010 work")
	f.mustZn(wt, "finish", "c0010")
	f.writeLandingReviewAndTrace(wt, "c0010")
	f.mustZn(wt, "done", "R0010", "--direct")

	f.publishAddedDesign("c0100", "R0010 c0010 layer", "")
	f.approveOnMain("c0100")
	f.mustZn(wt, "start", "R0010")
	f.commitWork(wt, "c0100.txt", "tail\n", "c0100 work")
	f.mustZn(wt, "finish", "c0100")
	f.writeLandingReviewAndTrace(wt, "c0100")
	f.mustZn(wt, "done", "R0010", "--direct")

	f.mustGit(f.main, "pull", "-q", "--ff-only", "origin", "main")
	if _, err := os.Stat(filepath.Join(f.main, ".trackers/z-nile/rafts/done/R0010")); err != nil {
		t.Fatalf("expected R0010 in done/ after final landing: %v", err)
	}
}

func TestAC9_RejectAndStop(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := f.raftWorktree()
	f.mustZn(wt, "new", "issue", "c", "first-wait", "--raft", "R0010", "--wait", "--found", "R0010 c0010 review-001 F1", "--before", "c0010")
	f.mustZn(wt, "new", "issue", "c", "second-wait", "--raft", "R0010", "--wait", "--found", "R0010 c0010 review-001 F2", "--before", "c0100")

	// Non-TTY and ZN_DISPATCH=1 must refuse before accepting.
	if _, _, code := f.zn(wt, "reject", "c0100", "--lesson", "zz-rules/not-worth"); code == 0 {
		t.Fatal("reject without TTY must refuse")
	}
	if code, _ := f.runPTY(wt, []string{"ZN_DISPATCH=1"}, "reject", "c0100", "--lesson", "zz-rules/not-worth"); code == 0 {
		t.Fatal("reject under ZN_DISPATCH=1 must refuse")
	}
	// Under a PTY, ordinary lesson must refuse naming not-worth-doing.
	f.mustGit(f.main, "pull", "-q", "--ff-only", "origin", "main")
	f.write(f.main, "z-nile/skills/zz-rules/lessons/ordinary.md", "---\ntitle: Ordinary\nwhen: both\ntags: [style]\ncheck: Ordinary?\nfrom: fixture\n---\n\nOrdinary.\n")
	f.mustGit(f.main, "add", "z-nile/skills/zz-rules/lessons/ordinary.md")
	f.mustGit(f.main, "commit", "-q", "-m", "ordinary lesson")
	f.mustGit(f.main, "push", "-q", "origin", "main")
	f.mustGit(wt, "fetch", "-q", "origin", "main")
	if code, out := f.runPTY(wt, nil, "reject", "c0100", "--lesson", "zz-rules/ordinary"); code == 0 || !strings.Contains(out, "not-worth-doing") {
		t.Fatalf("reject with ordinary lesson under PTY must refuse naming not-worth-doing, got code=%d out=%q", code, out)
	}
	// Valid PTY reject removes c0100 and re-points c0101 from before: c0100 to before: c0010.
	if code, out := f.runPTY(wt, nil, "reject", "c0100", "--lesson", "zz-rules/not-worth"); code != 0 {
		t.Fatalf("valid PTY reject failed (%d):\n%s", code, out)
	}
	if got := f.readOrigin(".trackers/z-nile/issues/active/c0101/c0101.md"); !strings.Contains(got, "before: c0010") {
		t.Fatalf("reject must re-point follower c0101 to before: c0010, got:\n%s", got)
	}
	// Stop keeps remaining waiting member c0101 inside R0010.
	f.mustGit(f.main, "pull", "-q", "--ff-only", "origin", "main")
	f.mustZn(f.main, "stop", "R0010")
	raftDoc := f.readOrigin(".trackers/z-nile/rafts/R0010/R0010.md")
	if !strings.Contains(raftDoc, "c0101") {
		t.Fatalf("stop must keep waiting added issue c0101 as member of R0010:\n%s", raftDoc)
	}
}

func TestAC10_NoAddedIssueLandsWhole(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := f.raftWorktree()
	f.mustZn(wt, "start", "R0010")
	f.commitWork(wt, "c0010.txt", "ok\n", "c0010 work")
	f.mustZn(wt, "finish", "c0010")
	f.writeLandingReviewAndTrace(wt)
	f.mustZn(wt, "done", "R0010", "--direct")
	f.mustGit(f.main, "pull", "-q", "--ff-only", "origin", "main")
	if _, err := os.Stat(filepath.Join(f.main, ".trackers/z-nile/rafts/done/R0010")); err != nil {
		t.Fatalf("expected R0010 in done/ after whole landing: %v", err)
	}
}

func TestAC11_ReviewAnswers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := f.raftWorktree()
	f.mustZn(wt, "start", "R0010")
	f.mustZn(wt, "new", "issue", "c", "front-fix", "--raft", "R0010", "--wait", "--found", "R0010 c0010 review-001 F1", "--before", "c0010")
	f.commitWork(wt, "c0010.txt", "work\n", "c0010 work")
	f.mustZn(wt, "finish", "c0010")

	// Legacy deferred stays accepted and done prints legacy notice once.
	f.mustGit(f.main, "pull", "-q", "--ff-only", "origin", "main")
	f.write(f.main, ".trackers/z-nile/issues/c0099/c0099.md", issueDoc("c0099", "Backlog", "", "ready", ""))
	f.mustGit(f.main, "add", "-A")
	f.mustGit(f.main, "commit", "-q", "-m", "backlog c0099")
	f.mustGit(f.main, "push", "-q", "origin", "main")
	f.write(wt, ".trackers/z-nile/rafts/active/R0010/final-review-001.md", "# Final review 001: R0010\n\n### F1 [low] nit\nEvidence: x\n\nVerdict: revise\n")
	f.write(wt, ".trackers/z-nile/rafts/active/R0010/final-refute-001.md", "# Final refute 001: R0010\n\n- F1: deferred c0099: legacy\n")
	f.mustGit(wt, "add", "-A")
	f.mustGit(wt, "commit", "-q", "-m", "final review deferred")
	_, errOut, code := f.zn(wt, "done", "R0010", "--direct")
	if code == 0 || !strings.Contains(errOut, "c0100") {
		t.Fatalf("done must still block on waiting c0100, got code=%d stderr=%q", code, errOut)
	}
	// Reject c0100 via PTY so done reaches final-refute-001.md and prints the legacy notice.
	if pCode, pOut := f.runPTY(wt, nil, "reject", "c0100", "--lesson", "zz-rules/not-worth"); pCode != 0 {
		t.Fatalf("reject c0100 failed (%d): %s", pCode, pOut)
	}
	traceOut := fillTraceRows(f.mustZn(wt, "trace", "R0010"), "c0010", "c0010.txt")
	f.write(wt, ".trackers/z-nile/rafts/active/R0010/trace.md", traceOut)
	f.mustGit(wt, "add", ".trackers/z-nile/rafts/active/R0010/")
	f.mustGit(wt, "commit", "-q", "-m", "trace")
	f.mustGit(wt, "push", "-q", "origin", "HEAD")
	doneOut := f.mustZn(wt, "done", "R0010", "--direct")
	if !strings.Contains(doneOut, "deferred is legacy (c0394)") {
		t.Fatalf("done must print legacy deferred notice once, got:\n%s", doneOut)
	}
}

func TestAC12_BoundIssueAtDesign(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "pickman")
	f.write(f.main, ".trackers/z-nile/issues/c0020/c0020.md", strings.Replace(issueDoc("c0020", "Parent", "", "ready", "idea: challenged\n"), "status: active-one-two-three", "status: new-one-two-three", 1))
	f.write(f.main, ".trackers/z-nile/issues/c0020/idea-review-001.md", "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
	f.write(f.main, ".trackers/z-nile/issues/c0020/check.sh", "#!/usr/bin/env bash\necho 'PASS AC1'\n")
	f.mustGit(f.main, "add", "-A")
	f.mustGit(f.main, "commit", "-q", "-m", "parent")
	f.mustGit(f.main, "push", "-q", "origin", "main")
	f.mustZn(f.main, "status", "c0020", "preparing")

	out := f.mustZn(f.main, "new", "issue", "f", "bound-feat", "--with", "c0020", "--found", "c0020 design review 001 F1")
	if !strings.Contains(out, "f0100") {
		t.Fatalf("expected new bound issue id f0100, got: %q", out)
	}
	boundDoc := f.readOrigin(".trackers/z-nile/issues/f0100/f0100.md")
	for _, want := range []string{"with: c0020", "waits: approval", "found: c0020 design review 001 F1", "idea: finding"} {
		if !strings.Contains(boundDoc, want) {
			t.Errorf("bound issue doc missing %q:\n%s", want, boundDoc)
		}
	}
	// With pickman registered, refusal must come from --with project-mismatch guard (not unknown project).
	if _, errOut, code := f.zn(f.main, "new", "issue", "c", "wrong-proj", "--with", "c0020", "--project", "pickman", "--found", "x"); code == 0 || !strings.Contains(errOut, "issue's project") {
		t.Fatalf("expected --with project-mismatch refusal, got code=%d stderr=%q", code, errOut)
	}
	// Bound issue moves new -> preparing without an idea challenge.
	f.mustZn(f.main, "status", "f0100", "preparing")
	planOut := f.mustZn(f.main, "raft-plan")
	if !strings.Contains(planOut, "c0020") || !strings.Contains(planOut, "f0100") {
		t.Fatalf("raft-plan must group bound pair c0020 and f0100 together:\n%s", planOut)
	}
}

func TestAC13_SkillsAndFindingsRule(t *testing.T) {
	t.Parallel()
	root := znRoot(t)
	rulesB, err := os.ReadFile(filepath.Join(root, "z-nile", "skills", "zz-rules", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	rules := string(rulesB)
	if !strings.Contains(rules, "## Findings") {
		t.Error("zz-rules/SKILL.md must have ## Findings section")
	}
	if strings.Contains(rules, "## Emergent issues") {
		t.Error("zz-rules/SKILL.md must not retain ## Emergent issues section")
	}
	for _, want := range []string{"50", "not-worth-doing", "--wait", "--with", "--before"} {
		if !strings.Contains(rules, want) {
			t.Errorf("zz-rules/SKILL.md ## Findings missing %q", want)
		}
	}
	execB, err := os.ReadFile(filepath.Join(root, "z-nile", "skills", "zz-execute", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	execSkill := string(execB)
	if strings.Contains(execSkill, "Follow-ups filed:") {
		t.Error("zz-execute/SKILL.md must not retain Follow-ups filed:")
	}
	if !strings.Contains(execSkill, "Added issues waiting for approval:") {
		t.Error("zz-execute/SKILL.md must contain Added issues waiting for approval:")
	}
	for _, rel := range []string{"AGENTS.md", "z-nile/README.md"} {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "lesson-<slug>") {
			t.Errorf("%s must not tell agents to capture lesson-<slug> issues", rel)
		}
	}
}

func TestAC14_LessonsEveryLeadRule(t *testing.T) {
	t.Parallel()
	root := znRoot(t)
	rulesB, err := os.ReadFile(filepath.Join(root, "z-nile", "skills", "zz-rules", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	rules := string(rulesB)
	if !strings.Contains(rules, "**Every lead**") {
		t.Error("zz-rules/SKILL.md ## Lessons must contain **Every lead** bullet")
	}
	if strings.Contains(rules, "lesson-<slug>") {
		t.Error("zz-rules/SKILL.md must not instruct capturing lesson-<slug> issues")
	}
	agentsB, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(agentsB), "lesson-<slug>") {
		t.Error("AGENTS.md must not instruct capturing lesson-<slug> issues")
	}
}

func TestAC15_ZnileDocsAndLessonStaging(t *testing.T) {
	t.Parallel()
	root := znRoot(t)
	ideaB, err := os.ReadFile(filepath.Join(root, "z-nile", "skills", "z-idea", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	ideaSkill := strings.ToLower(string(ideaB))
	if !strings.Contains(ideaSkill, "second") || !strings.Contains(ideaSkill, "lesson") {
		t.Errorf("z-idea/SKILL.md must state the z-nile ticket rule (user ask or second occurrence; first incident is a lesson)")
	}
	f := newFixture(t)
	// First confirm c0455 staging still fails an ordinary un-cited lesson (run with ZN_LESSONS_HARVEST=run so fixture's suspended setting does not skip it).
	f.write(f.main, "z-nile/skills/zz-rules/lessons/ordinary.md", "---\ntitle: Ordinary\nwhen: both\ntags: [style]\ncheck: Ordinary?\nfrom: fixture\n---\n\nOrdinary.\n")
	if out, errOut, code := f.run(f.main, f.bin, []string{"ZN_LESSONS_HARVEST=run"}, "lessons", "--check"); code == 0 || !strings.Contains(out+errOut, "ordinary") {
		t.Fatalf("lessons --check must still reject ordinary un-cited lesson under c0455, got code=%d out=%s err=%s", code, out, errOut)
	}
	// Removing ordinary.md leaves only tags: [not-worth-doing], which must pass.
	if err := os.Remove(filepath.Join(f.main, "z-nile/skills/zz-rules/lessons/ordinary.md")); err != nil {
		t.Fatal(err)
	}
	if out, errOut, code := f.run(f.main, f.bin, []string{"ZN_LESSONS_HARVEST=run"}, "lessons", "--check"); code != 0 {
		t.Fatalf("lessons --check must accept tags: [not-worth-doing] lesson alone, got code=%d out=%s err=%s", code, out, errOut)
	}
}

func TestAC16_UsageListsNewFlagsAndReject(t *testing.T) {
	t.Parallel()
	bin := znBin(t)
	out, err := exec.Command(bin, "--help").CombinedOutput()
	if err != nil {
		t.Fatalf("zn --help failed: %v\n%s", err, out)
	}
	usage := string(out)
	for _, want := range []string{"--wait", "--before", "--found", "--with", "reject"} {
		if !strings.Contains(usage, want) {
			t.Errorf("zn --help missing %q", want)
		}
	}
}
