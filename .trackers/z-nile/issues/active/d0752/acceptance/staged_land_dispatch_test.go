// d0752 acceptance tests (black-box, standard library only).
// AC1: staged land under dispatch lands on origin/main, removes its stage, does not invoke git merge on the main
// checkout, does not log to violations.jsonl, and leaves the main checkout HEAD unchanged.
// AC2: non-dispatched staged land still fast-forwards the main checkout HEAD to origin/main via PullMain.
package d0752_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type d0752BrokerReq struct {
	Token string `json:"token"`
	SHA   string `json:"sha"`
	Base  string `json:"base"`
	Kind  string `json:"kind,omitempty"`
	ID    string `json:"id,omitempty"`
	Ref   string `json:"ref,omitempty"`
}

type d0752BrokerRes struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	SHA     string `json:"sha,omitempty"`
}

func d0752Top(t *testing.T) string {
	t.Helper()
	top := os.Getenv("D0752_TOP")
	if top == "" {
		t.Fatal("D0752_TOP is not set")
	}
	return top
}

func d0752ZnBin(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("D0752_ZN_BIN"); bin != "" {
		return bin
	}
	top := d0752Top(t)
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(top, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn failed: %v\n%s", err, out)
	}
	return bin
}

func d0752RealGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	for _, cand := range []string{"/Library/Developer/CommandLineTools/usr/bin/git", "/usr/bin/git"} {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	g, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath(git): %v", err)
	}
	return g
}

func d0752Run(t *testing.T, dir string, env []string, name string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), string(out)
		}
		t.Fatalf("%s %v failed to start: %v\n%s", name, args, err, out)
	}
	return 0, string(out)
}

func d0752GitSubcommand(fields []string) string {
	for i := 0; i < len(fields); i++ {
		arg := fields[i]
		if !strings.HasPrefix(arg, "-") {
			return arg
		}
		if arg == "--" {
			return ""
		}
		switch arg {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--super-prefix", "--config-env":
			i++
		}
	}
	return ""
}

func d0752SetupFixture(t *testing.T, znBin string) (mainDir, originDir, realGit string, baseEnv []string) {
	t.Helper()
	realGit = d0752RealGit(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	originDir = filepath.Join(root, "origin.git")
	mainDir = filepath.Join(root, "main")
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	baseEnv = []string{
		"PATH=" + filepath.Dir(realGit) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LAUNCHER_TOP=" + mainDir,
		"ZN_CALLER_CWD=" + mainDir,
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"PICKMAN_LAND_GATE=true",
	}
	if code, out := d0752Run(t, root, baseEnv, realGit, "init", "--bare", "-q", "-b", "main", originDir); code != 0 {
		t.Fatalf("init bare origin: %s", out)
	}
	if code, out := d0752Run(t, root, baseEnv, realGit, "clone", "-q", originDir, mainDir); code != 0 {
		t.Fatalf("clone main: %s", out)
	}
	files := map[string]string{
		".gitignore":          ".cache/\n",
		"z-nile/lib/fence.sh": "pickman_guarded() { echo unguarded; }\n",
		"z-nile/projects.toml": `[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`,
		"z-nile/settings.toml": `[tracker]
mode = "in-repo"

[gate]
lessons_harvest = "suspended"
`,
		".trackers/next": "issue 100 clear-sky\nraft 100 clear-sky\n",
		".trackers/z-nile/issues/c0010/c0010.md": `---
id: c0010
type: chore
title: First chore
slug: first-chore
raft: 
depends_on: []
tributary: gate
emergent: false
design: draft
risk: easy
created: 2026-12-23
idea: challenged
status: new-amber-sunny-crimson
---

# c0010: First chore

## Problem
- The first chore is missing.

## Solution
- Add the first chore.

## Design
### Short note
- Problem: the first chore is missing.
- Change: add the first chore.
- Files: ` + "`z-nile/go/example.go`" + `
- Test: ` + "`tests/example.spec.luau`" + `
- Risk: low.

## Regression guard
Overrides: none

## Acceptance criteria
### Checked
- AC1: ` + "`tests/example.spec.luau`" + `
`,
		".trackers/z-nile/issues/c0010/check.sh":           "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n",
		".trackers/z-nile/issues/c0010/idea-review-001.md": "# Idea review 001\n\n## Findings\n\n- F1: none\n\n## Verdict\n\napprove\n",
		".trackers/z-nile/issues/c0010/idea-refute-001.md": "# Idea refute 001\n\n- F1: revised\n",
	}
	for rel, content := range files {
		p := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Copy the repository's real z-nile/bin/git wrapper and the built zn binary into the fixture main checkout.
	wrapSrc := filepath.Join(d0752Top(t), "z-nile", "bin", "git")
	wrapBytes, err := os.ReadFile(wrapSrc)
	if err != nil {
		t.Fatalf("read z-nile/bin/git: %v", err)
	}
	wrapDst := filepath.Join(mainDir, "z-nile", "bin", "git")
	if err := os.MkdirAll(filepath.Dir(wrapDst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wrapDst, wrapBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, out := d0752Run(t, mainDir, baseEnv, realGit, "add", "-A"); code != 0 {
		t.Fatalf("git add: %s", out)
	}
	if code, out := d0752Run(t, mainDir, baseEnv, realGit, "commit", "-qm", "seed"); code != 0 {
		t.Fatalf("git commit: %s", out)
	}
	if code, out := d0752Run(t, mainDir, baseEnv, realGit, "push", "-q", "-u", "origin", "main"); code != 0 {
		t.Fatalf("git push: %s", out)
	}
	// Install zn into fixture .cache/bin/zn so the copied z-nile/bin/git invokes the test binary, never the repo's.
	znData, err := os.ReadFile(znBin)
	if err != nil {
		t.Fatalf("read zn binary: %v", err)
	}
	cacheZn := filepath.Join(mainDir, ".cache", "bin", "zn")
	if err := os.MkdirAll(filepath.Dir(cacheZn), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheZn, znData, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, out := d0752Run(t, mainDir, baseEnv, znBin, "status", "c0010", "preparing"); code != 0 {
		t.Fatalf("status preparing: exit %d\n%s", code, out)
	}
	if code, out := d0752Run(t, mainDir, baseEnv, znBin, "stage", "c0010", "--kind", "prep"); code != 0 {
		t.Fatalf("stage: exit %d\n%s", code, out)
	}
	docPath := filepath.Join(mainDir, ".cache", "plumbing", "c0010", ".trackers", "z-nile", "issues", "c0010", "c0010.md")
	rawDoc, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docPath, []byte(strings.Replace(string(rawDoc), "design: draft", "design: ready", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := d0752Run(t, mainDir, baseEnv, znBin, "status", "c0010", "prepared"); code != 0 {
		t.Fatalf("status prepared: exit %d\n%s", code, out)
	}
	return mainDir, originDir, realGit, baseEnv
}

func d0752StartBroker(t *testing.T, ctx context.Context, brokerDir, token, mainDir, originDir, realGit string, env []string) func() {
	t.Helper()
	if err := os.MkdirAll(brokerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stopCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stopCtx.Done():
				return
			default:
			}
			entries, _ := os.ReadDir(brokerDir)
			for _, e := range entries {
				name, ok := strings.CutSuffix(e.Name(), ".req")
				if !ok {
					continue
				}
				stem := filepath.Join(brokerDir, name)
				taken := stem + ".taken"
				if os.Rename(stem+".req", taken) != nil {
					continue
				}
				raw, err := os.ReadFile(taken)
				_ = os.Remove(taken)
				var req d0752BrokerReq
				res := d0752BrokerRes{Message: "bad request"}
				if err == nil && json.Unmarshal(raw, &req) == nil && req.Token == token {
					target := "refs/heads/main"
					if req.Ref != "" {
						target = req.Ref
					}
					cmd := exec.Command(realGit, "push", "-q", originDir, req.SHA+":"+target)
					cmd.Dir = mainDir
					cmd.Env = env
					if out, perr := cmd.CombinedOutput(); perr != nil {
						res = d0752BrokerRes{Message: strings.TrimSpace(string(out))}
					} else {
						res = d0752BrokerRes{OK: true, Message: "pushed", SHA: req.SHA}
					}
				}
				if b, merr := json.Marshal(res); merr == nil {
					tmp := stem + ".rtmp"
					if os.WriteFile(tmp, b, 0o600) == nil {
						_ = os.Rename(tmp, stem+".res")
					}
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	return func() {
		cancel()
		wg.Wait()
	}
}

func d0752WithSpy(t *testing.T, realGit string) (spyPath, logFile string) {
	t.Helper()
	dir := t.TempDir()
	spyPath = filepath.Join(dir, "git")
	logFile = filepath.Join(dir, "git.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"" + logFile + "\"\nexec \"" + realGit + "\" \"$@\"\n"
	if err := os.WriteFile(spyPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return spyPath, logFile
}

func d0752WithEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	seen := make(map[string]bool, len(overrides))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			out = append(out, kv)
			continue
		}
		if v, has := overrides[k]; has {
			seen[k] = true
			if v != "" {
				out = append(out, k+"="+v)
			}
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		if !seen[k] && v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func TestD0752AC1_StagedLandUnderDispatchSkipsPullMain(t *testing.T) {
	t.Parallel()
	znBin := d0752ZnBin(t)
	mainDir, originDir, realGit, baseEnv := d0752SetupFixture(t, znBin)

	_, beforeHeadRaw := d0752Run(t, mainDir, baseEnv, realGit, "rev-parse", "HEAD")
	beforeHead := strings.TrimSpace(beforeHeadRaw)

	dispatchDir := filepath.Join(mainDir, ".cache", "dispatch", "c0010")
	brokerDir := filepath.Join(dispatchDir, "broker")
	token := "d0752-test-token"
	stopBroker := d0752StartBroker(t, context.Background(), brokerDir, token, mainDir, originDir, realGit, baseEnv)
	defer stopBroker()

	spyGit, logFile := d0752WithSpy(t, realGit)
	var origPath string
	for _, kv := range baseEnv {
		if strings.HasPrefix(kv, "PATH=") {
			origPath = strings.TrimPrefix(kv, "PATH=")
			break
		}
	}
	dispatchEnv := d0752WithEnv(baseEnv, map[string]string{
		"PATH":              filepath.Join(mainDir, "z-nile", "bin") + string(os.PathListSeparator) + origPath,
		"ZN_REAL_GIT":       spyGit,
		"ZN_DISPATCH":       "1",
		"ZN_HEADLESS":       "1",
		"ZN_DISPATCH_DIR":   dispatchDir,
		"ZN_DISPATCH_HOME":  filepath.Join(mainDir, ".cache", "dispatch"),
		"ZN_STAGE_DIR":      filepath.Join(mainDir, ".cache", "plumbing", "c0010"),
		"ZN_STAGE_ROOT":     mainDir,
		"ZN_PUBLISH_BROKER": brokerDir,
		"ZN_PUBLISH_TOKEN":  token,
	})

	code, out := d0752Run(t, mainDir, dispatchEnv, znBin, "land", "--prep", "c0010")
	if code != 0 {
		t.Fatalf("zn land --prep c0010 under dispatch failed (exit %d):\n%s", code, out)
	}
	if strings.Contains(out, "the main checkout was not brought up to") {
		t.Fatalf("unexpected PullMain warning under dispatch:\n%s", out)
	}
	if code, doc := d0752Run(t, originDir, baseEnv, realGit, "show", "main:.trackers/z-nile/issues/c0010/c0010.md"); code != 0 || !strings.Contains(doc, "design: ready") {
		t.Fatalf("origin/main missing landed design: ready (exit %d):\n%s", code, doc)
	}
	if _, err := os.Stat(filepath.Join(mainDir, ".cache", "plumbing", "c0010")); !os.IsNotExist(err) {
		t.Fatalf("stage directory still exists after land: %v", err)
	}
	violationsPath := filepath.Join(dispatchDir, "violations.jsonl")
	if raw, err := os.ReadFile(violationsPath); err == nil && strings.TrimSpace(string(raw)) != "" {
		t.Fatalf("staged land under dispatch recorded wrap-git violation(s) in %s:\n%s", violationsPath, string(raw))
	}
	rawLog, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read git spy log: %v", err)
	}
	for _, line := range strings.Split(string(rawLog), "\n") {
		if d0752GitSubcommand(strings.Fields(line)) == "merge" {
			t.Fatalf("staged land under dispatch invoked git merge in main checkout: %q\nfull log:\n%s", line, string(rawLog))
		}
	}
	_, afterHeadRaw := d0752Run(t, mainDir, baseEnv, realGit, "rev-parse", "HEAD")
	if afterHead := strings.TrimSpace(afterHeadRaw); afterHead != beforeHead {
		t.Fatalf("shared main checkout HEAD moved under dispatch: before=%s after=%s", beforeHead, afterHead)
	}
}

func TestD0752AC2_StagedLandNonDispatchedRunsPullMain(t *testing.T) {
	t.Parallel()
	znBin := d0752ZnBin(t)
	mainDir, originDir, realGit, baseEnv := d0752SetupFixture(t, znBin)

	cleanEnv := d0752WithEnv(baseEnv, map[string]string{
		"ZN_DISPATCH":       "",
		"ZN_DISPATCH_DIR":   "",
		"ZN_PUBLISH_BROKER": "",
		"ZN_HEADLESS":       "",
	})
	code, out := d0752Run(t, mainDir, cleanEnv, znBin, "land", "--prep", "c0010")
	if code != 0 {
		t.Fatalf("non-dispatched zn land --prep c0010 failed (exit %d):\n%s", code, out)
	}
	_, originHeadRaw := d0752Run(t, originDir, baseEnv, realGit, "rev-parse", "main")
	originHead := strings.TrimSpace(originHeadRaw)
	_, mainHeadRaw := d0752Run(t, mainDir, baseEnv, realGit, "rev-parse", "HEAD")
	mainHead := strings.TrimSpace(mainHeadRaw)
	if mainHead != originHead {
		t.Fatalf("non-dispatched staged land did not fast-forward main checkout: main=%s origin=%s", mainHead, originHead)
	}
}
