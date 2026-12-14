package f0564_acceptance_test

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func goModuleRootAC2(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func sha256HexAC2(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func cleanPathAC2() string {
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

func realGitAC2(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, seg := range filepath.SplitList(cleanPathAC2()) {
		cand := filepath.Join(seg, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func baseEnvAC2(home, ceiling, znBin, liveBin, liveDir, liveRoot string) []string {
	var out []string
	drop := []string{
		"CLAUDECODE=", "AI_AGENT=", "CLAUDE_CODE_SESSION_ID=", "CURSOR_AGENT=",
		"GROK_SESSION_ID=", "KIMI_SESSION_ID=", "KIMI_CODE_SESSION_ID=",
		"ANTIGRAVITY_AGENT=", "ANTIGRAVITY_CONVERSATION_ID=",
		"ZN_DISPATCH", "ZN_APPROVE_SESSION=", "ZN_CLI=", "ZN_REAL_GIT=", "ZN_REAL_GH=",
		"ZN_ACTOR=", "ZN_VIA=", "ZN_HEADLESS=",
		"ZN_PUBLISH_BROKER=", "ZN_PUBLISH_TOKEN=", "ZN_WORKER=", "ZN_WORKER_PID=",
		"ZN_LIVE=", "ZN_LIVE_DIR=", "ZN_LIVE_ROOT=", "ZN_LIVE_BIN=",
		"ZN_GO_BIN=", "ZN_PREBUILT_ZN=", "ZN_LAUNCHER_TOP=",
		"GIT_DIR=", "GIT_WORK_TREE=", "GIT_INDEX_FILE=", "GIT_COMMON_DIR=", "GIT_CONFIG_",
		"PICKMAN_PUBLISH=", "PICKMAN_FENCE_SPECS=", "PICKMAN_TEST_FENCE=", "PICKMAN_WATCH_NET=",
		"PATH=", "HOME=", "XDG_CONFIG_HOME=", "XDG_CACHE_HOME=", "XDG_DATA_HOME=", "XDG_STATE_HOME=", "GH_CONFIG_DIR=",
	}
	for _, kv := range os.Environ() {
		skip := false
		for _, p := range drop {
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
		"PATH="+cleanPathAC2(),
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"XDG_CACHE_HOME="+filepath.Join(home, ".cache"),
		"XDG_DATA_HOME="+filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME="+filepath.Join(home, ".local", "state"),
		"GH_CONFIG_DIR="+filepath.Join(home, ".config", "gh"),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_CEILING_DIRECTORIES="+ceiling,
		"PICKMAN_FENCE_SPECS=1",
		"PICKMAN_WATCH_NET=off",
		"ZN_GO_BIN="+znBin,
		"ZN_PREBUILT_ZN="+znBin,
		"ZN_LIVE_BIN="+liveBin,
		"ZN_LIVE_DIR="+liveDir,
		"ZN_LIVE_ROOT="+liveRoot,
	)
	return out
}

func runCmdAC2(t *testing.T, dir string, env []string, stdin string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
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
			t.Fatalf("exec %s %v: %v", name, args, err)
		}
	}
	return code, out.String(), errb.String()
}

func mustGitAC2(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	code, out, errb := runCmdAC2(t, dir, env, "", realGitAC2(t), args...)
	if code != 0 {
		t.Fatalf("git %v in %s failed (exit %d):\nstdout:\n%s\nstderr:\n%s", args, dir, code, out, errb)
	}
	return strings.TrimSpace(out)
}

func writeFileAC2(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func dialUnixJSONAC2(t *testing.T, sock string, req map[string]any) map[string]any {
	t.Helper()
	conn, err := net.DialTimeout("unix", sock, 2*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", sock, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	raw, _ := json.Marshal(req)
	raw = append(raw, '\n')
	if _, err := conn.Write(raw); err != nil {
		t.Fatalf("write socket: %v", err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read socket: %v", err)
	}
	var rep map[string]any
	if err := json.Unmarshal(line, &rep); err != nil {
		t.Fatalf("decode socket reply %q: %v", string(line), err)
	}
	return rep
}

func httpReqAC2(t *testing.T, method, url, host, origin, site, token, body string) (int, http.Header, string) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if host != "" {
		req.Host = host
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if site != "" {
		req.Header.Set("Sec-Fetch-Site", site)
	}
	if token != "" {
		req.Header.Set("X-Zn-Token", token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, url, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

func TestAC2_RuleAndTriageRoutesEndToEnd(t *testing.T) {
	goRoot := goModuleRootAC2(t)
	realTop := filepath.Dir(filepath.Dir(goRoot))

	// Build native Go zn and znlive binaries into a temp bin directory.
	binDir := t.TempDir()
	znBin := filepath.Join(binDir, "zn")
	liveBin := filepath.Join(binDir, "znlive")
	for _, target := range [][2]string{{"./cmd/zn", znBin}, {"./cmd/znlive", liveBin}} {
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", target[1], target[0])
		cmd.Dir = goRoot
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s failed: %v\n%s", target[0], err, string(out))
		}
	}

	// Set up isolated fixture root, bare origin, and main checkout.
	root := t.TempDir()
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	home := filepath.Join(root, "home")
	originDir := filepath.Join(root, "origin.git")
	repoDir := filepath.Join(root, "repo")
	liveDir := filepath.Join(root, "live")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(liveDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sockDir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatalf("mkdirtemp sock: %v", err)
	}
	if realSock, serr := filepath.EvalSymlinks(sockDir); serr == nil {
		sockDir = realSock
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	env := baseEnvAC2(home, root, znBin, liveBin, liveDir, repoDir)
	mustGitAC2(t, root, env, "init", "--bare", originDir)
	mustGitAC2(t, root, env, "init", "-b", "main", repoDir)
	mustGitAC2(t, repoDir, env, "config", "user.name", "Owner Test")
	mustGitAC2(t, repoDir, env, "config", "user.email", "owner@example.invalid")
	mustGitAC2(t, repoDir, env, "remote", "add", "origin", originDir)

	// Copy canonical app files, templates/vendor (if present), and minimal launcher shim.
	for _, f := range []string{"index.html", "live.js"} {
		raw, rerr := os.ReadFile(filepath.Join(realTop, "z-nile", "app", f))
		if rerr != nil {
			t.Fatalf("read real app/%s: %v", f, rerr)
		}
		writeFileAC2(t, filepath.Join(repoDir, "z-nile", "app", f), string(raw), 0o644)
	}
	for _, rel := range []string{
		"z-nile/lib/fence.sh",
		"z-nile/templates/board.html",
		"z-nile/engine/board.html",
		"z-nile/vendor/marked.umd.js",
	} {
		if raw, rerr := os.ReadFile(filepath.Join(realTop, filepath.FromSlash(rel))); rerr == nil {
			writeFileAC2(t, filepath.Join(repoDir, filepath.FromSlash(rel)), string(raw), 0o644)
		}
	}
	writeFileAC2(t, filepath.Join(repoDir, "zn"), "#!/usr/bin/env bash\nexec \"$ZN_GO_BIN\" \"$@\"\n", 0o755)
	writeFileAC2(t, filepath.Join(repoDir, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers", "z-nile", "tributaries.toml"),
		"[[tributary]]\nname = \"alpha\"\npurpose = \"Alpha work.\"\n\n[[tributary]]\nname = \"beta\"\npurpose = \"Beta work.\"\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers", "pickman", "tributaries.toml"),
		"[[tributary]]\nname = \"gameplay\"\npurpose = \"Game work.\"\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers", "next"), "issue 20 alpha-beta\nraft 10 gamma-delta\n", 0o644)

	// Seed tracker items:
	// f0001: backlog idea-review with two unresolved Open to the human bullets.
	f0001Doc := `---
id: f0001
type: feature
title: Open idea bullets
slug: open-idea-bullets
raft: 
depends_on: []
tributary: alpha
emergent: false
design: draft
risk: normal
created: 2026-12-10
idea: challenged
status: new-amber-otter-lynx
---

# f0001: Open idea bullets

## Problem
- Needs ruling on idea challenge findings.

## Non-goals
- None.

## Solution
- Record ruling cleanly.

## Open to the human
- idea-review-001 F1: Should retries fail closed? Answer: yes, fail closed. Decision: (a) fail closed; (b) retry once.
- idea-review-001 F2: Keep strict mode? Answer: kept. Decision: keep or relax?
`
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0001/f0001.md"), f0001Doc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0001/idea-review-001.md"), "# Idea review 001\n\n## Findings\n\n- F1: Should retries fail closed?\n- F2: Keep strict mode?\n\n## Verdict\n\nrevise\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0001/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	// f0002: backlog issue on origin/main holding an earlier unruled bullet AND superseded by live .worktree/prep-design-open.
	f0002MainDoc := `---
id: f0002
type: feature
title: Design review open
slug: design-open
raft: 
depends_on: []
tributary: alpha
emergent: false
design: draft
risk: risky
created: 2026-12-10
idea: challenged
status: preparing-quiet-copper-lynx
---

# f0002: Design review open

## Problem
- Design review stops on an open bullet.

## Solution
- Rule in prep worktree.

## Open to the human
- idea-review-001 F1: Earlier main bullet superseded by prep worktree. Answer: kept. Decision: keep or drop?
`
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0002/f0002.md"), f0002MainDoc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0002/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	// R0001 + f0003: active raft on origin/main whose .worktree/R0001 top layer holds a final-review open bullet.
	r0001MainDoc := `---
id: R0001
type: feature
title: Active final review raft
slug: active-final-raft
issues: [f0003]
tributary: alpha
design: ready
single: true
created: 2026-12-10
status: active-sunny-otter-falcon
---

# R0001: Active final review raft

## Theme
Test active final review ruling.

## Order & dependencies
1. f0003

## Whole-raft design
None.

## Open to the human
none
`
	f0003Doc := `---
id: f0003
type: feature
title: Active raft member
slug: active-raft-member
raft: R0001
depends_on: []
tributary: alpha
emergent: false
design: ready
risk: normal
created: 2026-12-10
status: active-sunny-otter-falcon
---

# f0003: Active raft member

## Problem
- Member problem.

## Solution
- Member solution.

## Design
Member design.

## Acceptance criteria
### Checked
- AC1: ok

## Test plan
Mutants: mutants.md

## Open to the human
none
`
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/rafts/active/R0001/R0001.md"), r0001MainDoc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/rafts/active/R0001/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/active/f0003/f0003.md"), f0003Doc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/active/f0003/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	// d0004: backlog defect ticket for triage & rank & provenance.
	d0004Doc := `---
id: d0004
type: defect
title: Triage target defect
slug: triage-target-defect
raft: 
depends_on: [f0005]
tributary: alpha
emergent: false
design: draft
risk: normal
created: 2026-12-10
idea: challenged
status: new-brisk-otter-fox
---

# d0004: Triage target defect

## Problem
- Defect body must stay untouched during triage.

## Non-goals
- None.

## Solution
- Fix defect.

## Open to the human
none
`
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/d0004/d0004.md"), d0004Doc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/d0004/idea-review-001.md"), "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/d0004/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	// f0005: backlog feature ticket (initially depended on by d0004, later closed via POST /api/triage).
	f0005Doc := `---
id: f0005
type: feature
title: Closeable feature
slug: closeable-feature
raft: 
depends_on: []
tributary: alpha
emergent: false
design: draft
risk: normal
created: 2026-12-10
idea: challenged
status: new-quiet-lynx-fox
---

# f0005: Closeable feature

## Problem
- Feature to test non-defect fixes refusal and close flow.

## Solution
- Close as won't do.

## Open to the human
none
`
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0005/f0005.md"), f0005Doc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0005/idea-review-001.md"), "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n", 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0005/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	// f0006: backlog preparing ticket (must be refused with 409 on triage).
	f0006Doc := `---
id: f0006
type: feature
title: Preparing ticket
slug: preparing-ticket
raft: 
depends_on: []
tributary: alpha
emergent: false
design: draft
risk: normal
created: 2026-12-10
idea: challenged
status: preparing-calm-badger-owl
---

# f0006: Preparing ticket

## Problem
- Being prepared.

## Solution
- Must refuse triage while preparing.

## Open to the human
none
`
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0006/f0006.md"), f0006Doc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0006/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	// c0007: done chore (valid fixes/depends_on target; must be refused on rule/triage).
	c0007Doc := `---
id: c0007
type: chore
title: Done chore
slug: done-chore
raft: 
depends_on: []
tributary: alpha
emergent: false
design: ready
risk: easy
created: 2026-12-09
status: done
---

# c0007: Done chore

## Problem
- Already landed.

## Solution
- Done.

## Open to the human
none
`
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/done/c0007/c0007.md"), c0007Doc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/done/c0007/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	// R0002 + f0008: rafted backlog ticket (triage must refuse with 409 naming R0002 / unfold).
	r0002Doc := `---
id: R0002
type: feature
title: Backlog grouped raft
slug: backlog-grouped-raft
issues: [f0008]
tributary: alpha
design: ready
created: 2026-12-10
status: prepared-amber-fox-oak
---

# R0002: Backlog grouped raft

## Theme
Backlog raft protecting grouped hash.

## Order & dependencies
1. f0008

## Whole-raft design
None.

## Open to the human
none
`
	f0008Doc := `---
id: f0008
type: feature
title: Rafted backlog ticket
slug: rafted-backlog-ticket
raft: R0002
depends_on: []
tributary: alpha
emergent: false
design: ready
risk: normal
created: 2026-12-10
idea: challenged
status: prepared-amber-fox-oak
---

# f0008: Rafted backlog ticket

## Problem
- Grouped in R0002.

## Solution
- Triage must refuse while rafted.

## Open to the human
none
`
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/rafts/R0002/R0002.md"), r0002Doc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/rafts/R0002/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0008/f0008.md"), f0008Doc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0008/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	// f0009: unrafted prepared easy short-note ticket (raising risk must return 409 naming rework).
	f0009Doc := `---
id: f0009
type: feature
title: Prepared easy short note
slug: prepared-easy-short-note
raft: 
depends_on: []
tributary: alpha
emergent: false
design: ready
risk: easy
created: 2026-12-10
idea: challenged
status: prepared-calm-lynx-oak
---

# f0009: Prepared easy short note

## Problem
- Small prepared change.

## Solution
- Small fix.

## Design

### Short note
- Problem: Small prepared change.
- Change: Small fix.
- Files: ` + "`z-nile/README.md`" + `
- Test: ` + "`z-nile/tests/tooling/app-md.spec.luau`" + `
- Risk: Minimal.

## Acceptance criteria

### Checked
- AC1: ` + "`z-nile/tests/tooling/app-md.spec.luau`" + `

## Open to the human
none
`
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0009/f0009.md"), f0009Doc, 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0009/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	mustGitAC2(t, repoDir, env, "add", "-A")
	mustGitAC2(t, repoDir, env, "commit", "-m", "seed tracker")
	mustGitAC2(t, repoDir, env, "push", "-u", "origin", "main")

	// Create .worktree/prep-design-open holding f0002's design-review-002 open bullet (superseding origin/main's bullet).
	prepWT := filepath.Join(repoDir, ".worktree", "prep-design-open")
	mustGitAC2(t, repoDir, env, "worktree", "add", "-b", "prep-design-open", prepWT, "origin/main")
	f0002PrepDoc := strings.Replace(f0002MainDoc,
		"## Open to the human\n- idea-review-001 F1: Earlier main bullet superseded by prep worktree. Answer: kept. Decision: keep or drop?\n",
		"## Open to the human\n- design-review-002 F1: Strict cap on triage payload. Answer: refuted, 64 KiB matches f0482. Decision: (a) keep 64 KiB; (b) raise to 256 KiB.\n", 1)
	writeFileAC2(t, filepath.Join(prepWT, ".trackers/z-nile/issues/f0002/f0002.md"), f0002PrepDoc, 0o644)
	writeFileAC2(t, filepath.Join(prepWT, ".trackers/z-nile/issues/f0002/design-review-002.md"), "# Design review 002\n\n### F1 [high] cap\n\nVerdict: changes\n", 0o644)
	mustGitAC2(t, prepWT, env, "add", "-A")
	mustGitAC2(t, prepWT, env, "commit", "-m", "prep: f0002 open bullet")
	mustGitAC2(t, prepWT, env, "push", "-u", "origin", "prep-design-open")

	// Create .worktree/R0001 on top layer R0001/1/f0003 with a valid finish commit, trace.md, and final-review open bullet.
	raftWT := filepath.Join(repoDir, ".worktree", "R0001")
	mustGitAC2(t, repoDir, env, "worktree", "add", "-b", "R0001/1/f0003", raftWT, "origin/main")
	writeFileAC2(t, filepath.Join(raftWT, "z-nile", "f0003_impl.txt"), "impl\n", 0o644)
	mustGitAC2(t, raftWT, env, "add", "-A")
	mustGitAC2(t, raftWT, env, "commit", "-m", "f0003: Active raft member")
	finishSHA := mustGitAC2(t, raftWT, env, "rev-parse", "HEAD")
	traceDoc := fmt.Sprintf("# Trace: R0001\n\nCommit: %s\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n| f0003:P1: Member problem. | .trackers/z-nile/issues/active/f0003/f0003.md:19 | .trackers/z-nile/issues/active/f0003/check.sh:2 | z-nile/f0003_impl.txt:1 |\n| f0003:S1: Member solution. | .trackers/z-nile/issues/active/f0003/f0003.md:22 | .trackers/z-nile/issues/active/f0003/check.sh:2 | z-nile/f0003_impl.txt:1 |\n| f0003:AC1: ok | .trackers/z-nile/issues/active/f0003/f0003.md:29 | .trackers/z-nile/issues/active/f0003/check.sh:2 | z-nile/f0003_impl.txt:1 |\n\n## Source files\n\n| file | claims |\n|---|---|\n| z-nile/f0003_impl.txt | f0003:P1, f0003:S1, f0003:AC1 |\n", finishSHA)
	writeFileAC2(t, filepath.Join(raftWT, ".trackers/z-nile/rafts/active/R0001/trace.md"), traceDoc, 0o644)
	mustGitAC2(t, raftWT, env, "add", "-A")
	mustGitAC2(t, raftWT, env, "commit", "-m", "tracker: trace R0001")
	r0001TopDoc := strings.Replace(r0001MainDoc, "## Open to the human\nnone\n",
		"## Open to the human\n- F1: Final review found edge case. Answer: refuted, covered by unit test. Decision: accept answer or require extra test.\n", 1)
	writeFileAC2(t, filepath.Join(raftWT, ".trackers/z-nile/rafts/active/R0001/R0001.md"), r0001TopDoc, 0o644)
	writeFileAC2(t, filepath.Join(raftWT, ".trackers/z-nile/rafts/active/R0001/final-review-001.md"), "# Final review 001\n\n### F1 [high] edge case\n\nVerdict: changes\n", 0o644)
	writeFileAC2(t, filepath.Join(raftWT, ".trackers/z-nile/rafts/active/R0001/final-refute-001.md"), "- F1: refuted: covered by unit test\n", 0o644)
	mustGitAC2(t, raftWT, env, "add", "-A")
	mustGitAC2(t, raftWT, env, "commit", "-m", "R0001: final-review open bullet")
	mustGitAC2(t, raftWT, env, "push", "-u", "origin", "R0001/1/f0003")

	// Refresh live facts before starting daemon.
	if code, out, errb := runCmdAC2(t, repoDir, env, "", znBin, "board", "-O"); code != 0 {
		t.Fatalf("zn board -O failed (exit %d):\n%s\n%s", code, out, errb)
	}

	// Start znlive serve in fixture mode with --repo and short --sock-dir; discover socket via <liveDir>/socket pointer.
	var daemonErr bytes.Buffer
	daemon := exec.Command(liveBin, "serve", "--dir", liveDir, "--sock-dir", sockDir, "--repo", repoDir)
	daemon.Dir = repoDir
	daemon.Env = env
	daemon.Stderr = &daemonErr
	daemon.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := daemon.Start(); err != nil {
		t.Fatalf("start znlive serve: %v", err)
	}
	t.Cleanup(func() {
		if daemon.Process != nil {
			_ = syscall.Kill(-daemon.Process.Pid, syscall.SIGTERM)
			_ = daemon.Wait()
		}
	})

	var sockPath string
	deadline := time.Now().Add(9 * time.Second)
	for time.Now().Before(deadline) {
		if b, rerr := os.ReadFile(filepath.Join(liveDir, "socket")); rerr == nil {
			cand := strings.TrimSpace(string(b))
			if cand != "" {
				if c, derr := net.DialTimeout("unix", cand, 200*time.Millisecond); derr == nil {
					_ = c.Close()
					sockPath = cand
					break
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if sockPath == "" {
		t.Fatalf("znlive socket never became dialable; stderr:\n%s", daemonErr.String())
	}

	// Mint owner token over Unix socket.
	ownerRep := dialUnixJSONAC2(t, sockPath, map[string]any{
		"op":            "app",
		"proto":         1,
		"dir":           liveDir,
		"owner":         true,
		"page":          filepath.Join(repoDir, "z-nile", "app", "index.html"),
		"explicit_page": false,
		"owner_home":    home,
		"owner_path":    cleanPathAC2(),
		"owner_env":     env,
	})
	if ok, _ := ownerRep["ok"].(bool); !ok {
		t.Fatalf("owner app mint failed: %#v", ownerRep)
	}
	addr, _ := ownerRep["addr"].(string)
	tok, _ := ownerRep["token"].(string)
	if len(tok) != 64 || !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatalf("failed to mint owner token: %#v", ownerRep)
	}
	baseURL := "http://" + addr
	host := addr

	// ---- Block A: HTTP security guards on /api/rule and /api/triage ----
	for _, route := range []string{"/api/rule", "/api/triage"} {
		for _, m := range []string{"GET", "PUT", "DELETE"} {
			st, hdr, _ := httpReqAC2(t, m, baseURL+route, host, baseURL, "same-origin", tok, "")
			if st != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 405", m, route, st)
			}
			if hdr.Get("Allow") != "POST" {
				t.Fatalf("%s %s Allow=%q, want POST", m, route, hdr.Get("Allow"))
			}
		}
		// Bad Host -> 403
		if st, _, _ := httpReqAC2(t, "POST", baseURL+route, "evil.example:80", baseURL, "same-origin", tok, `{}`); st != 403 {
			t.Fatalf("POST %s bad host = %d, want 403", route, st)
		}
		// Bad Origin -> 403
		if st, _, _ := httpReqAC2(t, "POST", baseURL+route, host, "http://evil.example", "same-origin", tok, `{}`); st != 403 {
			t.Fatalf("POST %s bad origin = %d, want 403", route, st)
		}
		// Bad Sec-Fetch-Site -> 403
		if st, _, _ := httpReqAC2(t, "POST", baseURL+route, host, baseURL, "cross-site", tok, `{}`); st != 403 {
			t.Fatalf("POST %s bad Sec-Fetch-Site = %d, want 403", route, st)
		}
		// Missing / wrong token -> 401 naming ./zn app --owner
		st, hdr, body := httpReqAC2(t, "POST", baseURL+route, host, baseURL, "same-origin", strings.Repeat("0", 64), `{}`)
		if st != 401 || !strings.Contains(body, "./zn app --owner") {
			t.Fatalf("POST %s bad token = %d %q, want 401 naming ./zn app --owner", route, st, body)
		}
		if hdr.Get("Cache-Control") != "no-store" || hdr.Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("POST %s headers Cache-Control=%q ACAO=%q", route, hdr.Get("Cache-Control"), hdr.Get("Access-Control-Allow-Origin"))
		}
		// Oversized body > 64 KiB -> 413
		big := `{"id":"f0001","pad":"` + strings.Repeat("a", 70*1024) + `"}`
		if st, _, _ := httpReqAC2(t, "POST", baseURL+route, host, baseURL, "same-origin", tok, big); st != 413 {
			t.Fatalf("POST %s oversized = %d, want 413", route, st)
		}
	}
	// Strict JSON: reject bulk fields, prose fields, and transition fields on /api/triage (Non-goals).
	for _, badBody := range []string{
		`{"ids":["d0004","f0005"],"risk":"risky"}`,
		`{"id":"d0004","hash":"` + sha256HexAC2(d0004Doc) + `","problem":"overwrite"}`,
		`{"id":"d0004","hash":"` + sha256HexAC2(d0004Doc) + `","action":"ready"}`,
		`{"id":"R0001","hash":"` + sha256HexAC2(r0001MainDoc) + `","risk":"risky"}`,
		`{"id":"d0004","hash":"` + sha256HexAC2(d0004Doc) + `"}`,
		`{"id":"d0004","hash":"` + sha256HexAC2(d0004Doc) + `","close":true,"risk":"easy","reason":"conflict"}`,
	} {
		if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok, badBody); st != 400 {
			t.Fatalf("POST /api/triage %s = %d %q, want 400", badBody, st, b)
		}
	}

	// ---- Block B: PreToolUse hook (guard-bash) & agentenv refusal ----
	for _, blockedCmd := range []string{
		`./zn rule --owner-rule f0001 --bullet F1 --hash ` + strings.Repeat("a", 64),
		`sh -c './zn triage --owner-triage d0004 --hash ` + strings.Repeat("a", 64) + `'`,
		`./zn close f0005 --owner-close --reason nope --hash ` + strings.Repeat("a", 64),
	} {
		hookIn := fmt.Sprintf(`{"tool_name":"Bash","tool_input":{"command":%q}}`, blockedCmd)
		code, out, errb := runCmdAC2(t, repoDir, env, hookIn, znBin, "guard-bash")
		if code == 0 || !strings.Contains(out+errb, "only the person records an approval") {
			t.Fatalf("guard-bash must refuse %q, got exit=%d out=%q err=%q", blockedCmd, code, out, errb)
		}
	}
	// Plain ./zn close stays allowed by guard-bash.
	plainCloseIn := `{"tool_name":"Bash","tool_input":{"command":"./zn close f0005 --reason \"duplicate\""}}`
	if code, out, errb := runCmdAC2(t, repoDir, env, plainCloseIn, znBin, "guard-bash"); code != 0 {
		t.Fatalf("guard-bash must allow plain ./zn close, got exit=%d out=%q err=%q", code, out, errb)
	}
	// Direct CLI calls with agentenv markers set must fail exit 2.
	agentEnv := append(append([]string(nil), env...), "CLAUDECODE=1")
	if code, _, _ := runCmdAC2(t, repoDir, agentEnv, `{"ruling":"ok"}`, znBin, "rule", "--owner-rule", "f0001", "--bullet", "idea-review-001 F1", "--hash", sha256HexAC2(f0001Doc)); code != 2 {
		t.Fatalf("zn rule --owner-rule under CLAUDECODE=1 exited %d, want 2", code)
	}
	if code, _, _ := runCmdAC2(t, repoDir, agentEnv, `{"risk":"risky"}`, znBin, "triage", "--owner-triage", "d0004", "--hash", sha256HexAC2(d0004Doc)); code != 2 {
		t.Fatalf("zn triage --owner-triage under CLAUDECODE=1 exited %d, want 2", code)
	}
	if code, _, _ := runCmdAC2(t, repoDir, agentEnv, "", znBin, "close", "f0005", "--owner-close", "--reason", "nope", "--hash", sha256HexAC2(f0005Doc)); code != 2 {
		t.Fatalf("zn close --owner-close under CLAUDECODE=1 exited %d, want 2", code)
	}

	// ---- Block C: GET /api/approvals surfaces open_rulings across all 3 review places ----
	st, _, apBody := httpReqAC2(t, "GET", baseURL+"/api/approvals", host, baseURL, "same-origin", "", "")
	if st != 200 {
		t.Fatalf("GET /api/approvals = %d %s", st, apBody)
	}
	var apView struct {
		State string `json:"state"`
		Facts struct {
			OpenRulings []struct {
				ID      string `json:"id"`
				Kind    string `json:"kind"`
				Place   string `json:"place"`
				Hash    string `json:"hash"`
				Bullets []struct {
					ID         string   `json:"id"`
					ReviewKind string   `json:"review_kind"`
					Options    []string `json:"options"`
				} `json:"bullets"`
			} `json:"open_rulings"`
		} `json:"facts"`
	}
	if err := json.Unmarshal([]byte(apBody), &apView); err != nil || apView.State != "ok" {
		t.Fatalf("decode /api/approvals: err=%v body=%s", err, apBody)
	}
	byOpenID := map[string]struct {
		place   string
		hash    string
		bullets int
	}{}
	for _, entry := range apView.Facts.OpenRulings {
		byOpenID[entry.ID] = struct {
			place   string
			hash    string
			bullets int
		}{entry.Place, entry.Hash, len(entry.Bullets)}
	}
	if byOpenID["f0001"].bullets != 2 || byOpenID["f0001"].place != "origin/main" {
		t.Fatalf("expected f0001 open_rulings (2 bullets at origin/main), got %+v", byOpenID)
	}
	if byOpenID["f0002"].bullets != 1 || byOpenID["f0002"].place != "prep-design-open" {
		t.Fatalf("expected f0002 open_rulings (1 bullet at prep-design-open), got %+v", byOpenID)
	}
	if byOpenID["R0001"].bullets != 1 || byOpenID["R0001"].place != ".worktree/R0001" {
		t.Fatalf("expected R0001 open_rulings (1 bullet at .worktree/R0001), got %+v", byOpenID)
	}

	// ---- Block D: POST /api/rule across origin/main, prep-<slug>, and active raft top layer ----
	// Wrong hash -> 409
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/rule", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0001","bullet":"idea-review-001 F1","ruling":"fail closed","hash":%q}`, strings.Repeat("f", 64))); st != 409 {
		t.Fatalf("POST /api/rule wrong hash = %d %q, want 409", st, b)
	}
	// Done item -> 409
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/rule", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"c0007","bullet":"F1","ruling":"ok","hash":%q}`, sha256HexAC2(c0007Doc))); st != 409 {
		t.Fatalf("POST /api/rule done item = %d %q, want 409", st, b)
	}
	// Record ruling on f0001 (origin/main backlog idea-review) -> 200
	st, _, rBody := httpReqAC2(t, "POST", baseURL+"/api/rule", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0001","bullet":"idea-review-001 F1","ruling":"(a) fail closed","hash":%q}`, byOpenID["f0001"].hash))
	if st != 200 || !strings.Contains(rBody, `"remaining":1`) {
		t.Fatalf("POST /api/rule f0001 F1 = %d %s", st, rBody)
	}
	var ruleResp struct {
		Hash string `json:"hash"`
	}
	_ = json.Unmarshal([]byte(rBody), &ruleResp)
	// Re-ruling already-ruled bullet -> 409
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/rule", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0001","bullet":"idea-review-001 F1","ruling":"again","hash":%q}`, ruleResp.Hash)); st != 409 {
		t.Fatalf("POST /api/rule already ruled = %d %q, want 409", st, b)
	}
	// Verify origin/main holds Ruled (user, YYYY-MM-DD): (a) fail closed and main checkout is clean.
	originF0001 := mustGitAC2(t, repoDir, env, "show", "origin/main:.trackers/z-nile/issues/f0001/f0001.md")
	if !strings.Contains(originF0001, "Ruled (user, ") || !strings.Contains(originF0001, "): (a) fail closed") {
		t.Fatalf("origin/main f0001 missing Ruled line:\n%s", originF0001)
	}
	if dirty := mustGitAC2(t, repoDir, env, "status", "--porcelain"); dirty != "" {
		t.Fatalf("main checkout dirty after /api/rule:\n%s", dirty)
	}

	// Record ruling on f0002 (prep-design-open design-review) -> 200 and pushed to origin/prep-design-open.
	st, _, rBody = httpReqAC2(t, "POST", baseURL+"/api/rule", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0002","bullet":"design-review-002 F1","ruling":"(a) keep 64 KiB","hash":%q}`, byOpenID["f0002"].hash))
	if st != 200 || !strings.Contains(rBody, `"remaining":0`) {
		t.Fatalf("POST /api/rule f0002 = %d %s", st, rBody)
	}
	originF0002Prep := mustGitAC2(t, repoDir, env, "show", "origin/prep-design-open:.trackers/z-nile/issues/f0002/f0002.md")
	if !strings.Contains(originF0002Prep, "Ruled (user, ") || !strings.Contains(originF0002Prep, "): (a) keep 64 KiB") {
		t.Fatalf("origin/prep-design-open f0002 missing Ruled line:\n%s", originF0002Prep)
	}
	// F4: Once prep-design-open rules its last bullet, GET /api/approvals must NOT resurface origin/main's unruled bullet for f0002,
	// and posting origin/main's hash must be refused with 409 (no fallback to origin/main while live prep-design-open supersedes it).
	st, _, apBodyAfterPrep := httpReqAC2(t, "GET", baseURL+"/api/approvals", host, baseURL, "same-origin", "", "")
	if st != 200 || strings.Contains(apBodyAfterPrep, `"id":"f0002"`) {
		t.Fatalf("GET /api/approvals resurfaced f0002 after prep-design-open ruled its last bullet: %d %s", st, apBodyAfterPrep)
	}
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/rule", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0002","bullet":"idea-review-001 F1","ruling":"stale main","hash":%q}`, sha256HexAC2(f0002MainDoc))); st != 409 {
		t.Fatalf("POST /api/rule origin/main fallback while live prep-design-open exists = %d %q, want 409", st, b)
	}

	// F5: Dirty active raft worktree (staged unrelated file) must be refused with 409 before committing.
	dirtyFile := filepath.Join(raftWT, "z-nile", "unrelated_staged.txt")
	writeFileAC2(t, dirtyFile, "staged\n", 0o644)
	mustGitAC2(t, raftWT, env, "add", "z-nile/unrelated_staged.txt")
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/rule", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"R0001","bullet":"F1","ruling":"Accept the author's answer","hash":%q}`, byOpenID["R0001"].hash)); st != 409 {
		t.Fatalf("POST /api/rule dirty .worktree/R0001 = %d %q, want 409", st, b)
	}
	mustGitAC2(t, raftWT, env, "reset", "HEAD", "--", "z-nile/unrelated_staged.txt")
	_ = os.Remove(dirtyFile)

	// Record ruling on R0001 (active raft final-review) -> 200, pushed to origin/R0001/1/f0003, and zn trace R0001 --check stays green.
	st, _, rBody = httpReqAC2(t, "POST", baseURL+"/api/rule", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"R0001","bullet":"F1","ruling":"Accept the author's answer","hash":%q}`, byOpenID["R0001"].hash))
	if st != 200 || !strings.Contains(rBody, `"remaining":0`) {
		t.Fatalf("POST /api/rule R0001 = %d %s", st, rBody)
	}
	originR0001Top := mustGitAC2(t, repoDir, env, "show", "origin/R0001/1/f0003:.trackers/z-nile/rafts/active/R0001/R0001.md")
	if !strings.Contains(originR0001Top, "Ruled (user, ") || !strings.Contains(originR0001Top, "Accept the author's answer") {
		t.Fatalf("origin/R0001/1/f0003 R0001.md missing Ruled line:\n%s", originR0001Top)
	}
	if code, tOut, tErr := runCmdAC2(t, raftWT, env, "", znBin, "trace", "R0001", "--check"); code != 0 {
		t.Fatalf("zn trace R0001 --check failed after POST /api/rule (exit %d):\nstdout:\n%s\nstderr:\n%s", code, tOut, tErr)
	}

	// ---- Block E: GET /api/units triage fields & POST /api/triage (metadata, rank+provenance, close) ----
	st, _, uBody := httpReqAC2(t, "GET", baseURL+"/api/units", host, baseURL, "same-origin", "", "")
	if st != 200 || !strings.Contains(uBody, `"project_tributaries"`) || !strings.Contains(uBody, `"doc_hash"`) {
		t.Fatalf("GET /api/units missing triage metadata: %d %s", st, uBody)
	}

	d0004Hash := sha256HexAC2(d0004Doc)
	f0005Hash := sha256HexAC2(f0005Doc)
	f0006Hash := sha256HexAC2(f0006Doc)

	// Refusals: preparing (409), rafted (409), unsafe prepared easy->normal risk raise (409), done (409), hash mismatch (409), non-defect fixes (400), unknown tributary (400), self-dep (400), cycle (409).
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0006","hash":%q,"risk":"risky"}`, f0006Hash)); st != 409 {
		t.Fatalf("POST /api/triage preparing = %d %q, want 409", st, b)
	}
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0008","hash":%q,"risk":"risky"}`, sha256HexAC2(f0008Doc))); st != 409 || !strings.Contains(b, "R0002") {
		t.Fatalf("POST /api/triage rafted backlog ticket = %d %q, want 409 naming R0002", st, b)
	}
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0009","hash":%q,"risk":"normal"}`, sha256HexAC2(f0009Doc))); st != 409 || !strings.Contains(b, "rework") {
		t.Fatalf("POST /api/triage prepared easy short-note risk raise = %d %q, want 409 naming rework", st, b)
	}
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"c0007","hash":%q,"risk":"risky"}`, sha256HexAC2(c0007Doc))); st != 409 {
		t.Fatalf("POST /api/triage done = %d %q, want 409", st, b)
	}
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"d0004","hash":%q,"risk":"risky"}`, strings.Repeat("e", 64))); st != 409 {
		t.Fatalf("POST /api/triage wrong hash = %d %q, want 409", st, b)
	}
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0005","hash":%q,"fixes":["c0007"]}`, f0005Hash)); st != 400 {
		t.Fatalf("POST /api/triage fixes on feature = %d %q, want 400", st, b)
	}
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"d0004","hash":%q,"tributary":"nonexistent"}`, d0004Hash)); st != 400 {
		t.Fatalf("POST /api/triage unknown tributary = %d %q, want 400", st, b)
	}
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"d0004","hash":%q,"dependsOn":["d0004"]}`, d0004Hash)); st != 400 {
		t.Fatalf("POST /api/triage self-dep = %d %q, want 400", st, b)
	}
	// Cycle: d0004 depends on f0005; setting f0005 dependsOn: [d0004] must return 409.
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0005","hash":%q,"dependsOn":["d0004"]}`, f0005Hash)); st != 409 {
		t.Fatalf("POST /api/triage cycle = %d %q, want 409", st, b)
	}
	// Close f0005 while d0004 depends on it -> 409 (live dependent).
	if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0005","hash":%q,"close":true,"reason":"not needed"}`, f0005Hash)); st != 409 {
		t.Fatalf("POST /api/triage close with live dependent = %d %q, want 409", st, b)
	}

	// Valid triage on d0004: update risk, tributary, dependsOn (dropping f0005, adding c0007), fixes, and rank=40.
	st, _, trBody := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"d0004","hash":%q,"risk":"risky","tributary":"beta","dependsOn":["c0007"],"fixes":["c0007"],"rank":40}`, d0004Hash))
	if st != 200 {
		t.Fatalf("POST /api/triage d0004 = %d %s", st, trBody)
	}
	var trResp struct {
		Hash string `json:"hash"`
	}
	_ = json.Unmarshal([]byte(trBody), &trResp)
	originD0004 := mustGitAC2(t, repoDir, env, "show", "origin/main:.trackers/z-nile/issues/d0004/d0004.md")
	if !strings.Contains(originD0004, "id: d0004\nrank: 40\n") || !strings.Contains(originD0004, "risk: risky\n") ||
		!strings.Contains(originD0004, "tributary: beta\n") || !strings.Contains(originD0004, "depends_on: [c0007]\n") ||
		!strings.Contains(originD0004, "fixes: [c0007]\n") || !strings.Contains(originD0004, "Defect body must stay untouched during triage.") {
		t.Fatalf("unexpected triaged d0004:\n%s", originD0004)
	}
	provD0004 := mustGitAC2(t, repoDir, env, "show", "origin/main:.trackers/z-nile/issues/d0004/provenance.md")
	if !strings.Contains(provD0004, "| ranked |") || !strings.Contains(provD0004, "rank=40; was=unset") {
		t.Fatalf("d0004 provenance.md missing ranked row:\n%s", provD0004)
	}

	// Unset rank via rank=0 -> deletes rank: and appends rank=unset; was=40 row.
	st, _, trBody2 := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"d0004","hash":%q,"rank":0}`, trResp.Hash))
	if st != 200 {
		t.Fatalf("POST /api/triage d0004 unset rank = %d %s", st, trBody2)
	}
	originD0004After := mustGitAC2(t, repoDir, env, "show", "origin/main:.trackers/z-nile/issues/d0004/d0004.md")
	if strings.Contains(originD0004After, "\nrank:") {
		t.Fatalf("rank: should be removed after rank=0:\n%s", originD0004After)
	}
	provD0004After := mustGitAC2(t, repoDir, env, "show", "origin/main:.trackers/z-nile/issues/d0004/provenance.md")
	if !strings.Contains(provD0004After, "rank=unset; was=40") {
		t.Fatalf("d0004 provenance.md missing unset ranked row:\n%s", provD0004After)
	}

	// F2: Verify priority rank works end-to-end in zn audit, zn list backlog, and zn work next:
	// First move f0005 into tributary "beta" unranked alongside d0004 (also unranked in "beta", both 0 unblocks);
	// zn work next beta picks lower-ID d0004: draft.
	st, _, moveBody := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0005","hash":%q,"tributary":"beta"}`, f0005Hash))
	if st != 200 {
		t.Fatalf("POST /api/triage f0005 tributary=beta = %d %s", st, moveBody)
	}
	var moveResp struct {
		Hash string `json:"hash"`
	}
	_ = json.Unmarshal([]byte(moveBody), &moveResp)
	f0005Hash = moveResp.Hash
	if code, nOut, nErr := runCmdAC2(t, repoDir, env, "", znBin, "work", "next", "beta"); code != 0 || !strings.Contains(nOut, "d0004: draft") {
		t.Fatalf("zn work next beta (unranked) = exit %d\nstdout:\n%s\nstderr:\n%s\nwant d0004: draft", code, nOut, nErr)
	}
	// Now set rank=1 on f0005 (higher ID than unranked d0004): zn audit passes, zn list backlog puts f0005 before d0004,
	// and zn work next beta picks f0005: draft ahead of lower-ID d0004.
	st, _, rankBody := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0005","hash":%q,"rank":1}`, f0005Hash))
	if st != 200 {
		t.Fatalf("POST /api/triage f0005 rank=1 = %d %s", st, rankBody)
	}
	var rankResp struct {
		Hash string `json:"hash"`
	}
	_ = json.Unmarshal([]byte(rankBody), &rankResp)
	f0005Hash = rankResp.Hash
	if code, aOut, aErr := runCmdAC2(t, repoDir, env, "", znBin, "audit"); code != 0 {
		t.Fatalf("zn audit failed with valid rank: 1 (exit %d):\n%s\n%s", code, aOut, aErr)
	}
	if code, lOut, lErr := runCmdAC2(t, repoDir, env, "", znBin, "list", "backlog"); code != 0 {
		t.Fatalf("zn list backlog failed (exit %d):\n%s\n%s", code, lOut, lErr)
	} else {
		idxF5 := strings.Index(lOut, "f0005")
		idxD4 := strings.Index(lOut, "d0004")
		if idxF5 < 0 || idxD4 < 0 || idxF5 > idxD4 {
			t.Fatalf("zn list backlog did not order rank: 1 f0005 ahead of unranked d0004:\n%s", lOut)
		}
	}
	if code, qOut, qErr := runCmdAC2(t, repoDir, env, "", znBin, "work", "next", "beta"); code != 0 || !strings.Contains(qOut, "f0005: draft") {
		t.Fatalf("zn work next beta (f0005 rank: 1) = exit %d\nstdout:\n%s\nstderr:\n%s\nwant f0005: draft", code, qOut, qErr)
	}

	// Close f0005: blank & multiline reasons refused (400), valid single-line closes cleanly (200).
	for _, badReason := range []string{"   ", "line one\nline two"} {
		body, _ := json.Marshal(map[string]any{"id": "f0005", "hash": f0005Hash, "close": true, "reason": badReason})
		if st, _, b := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok, string(body)); st != 400 {
			t.Fatalf("POST /api/triage close bad reason %q = %d %q, want 400", badReason, st, b)
		}
	}
	st, _, closeBody := httpReqAC2(t, "POST", baseURL+"/api/triage", host, baseURL, "same-origin", tok,
		fmt.Sprintf(`{"id":"f0005","hash":%q,"close":true,"reason":"superseded by f0564"}`, f0005Hash))
	if st != 200 || !strings.Contains(closeBody, `"closed":true`) {
		t.Fatalf("POST /api/triage close f0005 = %d %s", st, closeBody)
	}
	originF0005 := mustGitAC2(t, repoDir, env, "show", "origin/main:.trackers/z-nile/issues/f0005/f0005.md")
	if !strings.Contains(originF0005, "status: closed-") || !strings.Contains(originF0005, "wont_do: superseded by f0564") {
		t.Fatalf("origin/main f0005 not closed properly:\n%s", originF0005)
	}
	if dirty := mustGitAC2(t, repoDir, env, "status", "--porcelain"); dirty != "" {
		t.Fatalf("main checkout dirty after /api/triage:\n%s", dirty)
	}

	// ---- Block F: Direct negative publish.ValidateChanges guard suite via go test -overlay (zero writes to real repo) ----
	overlayDir := t.TempDir()
	guardTestSrc := `package publish_test

import (
	"strings"
	"testing"

	"znile/internal/publish"
	"znile/internal/ruletriage"
)

func TestF0564PublishGuardRefusals(t *testing.T) {
	roots := []string{".trackers/z-nile"}
	baseOpen := "---\nid: f0001\ntype: feature\ntitle: T\nslug: t\nraft: \ndepends_on: []\ntributary: alpha\ndesign: draft\nrisk: normal\nstatus: new-a-b-c\n---\n\n# f0001\n\n## Problem\n- P\n\n## Open to the human\n- F1: question\n"
	onOrigin := map[string]string{".trackers/z-nile/issues/f0001/f0001.md": "100644"}
	read := func(p string) (string, bool, error) {
		if p == ".trackers/z-nile/issues/f0001/f0001.md" {
			return baseOpen, true, nil
		}
		return "", false, nil
	}
	ruleOpts := publish.GuardOptions{
		ValidateOpenRule: func(_, _, existing, content string) error {
			return ruletriage.ValidatePublishOpenRule(existing, content)
		},
	}
	goodRule := baseOpen + "  Ruled (user, 2026-12-14): accepted\n"
	if err := publish.ValidateChanges([]publish.Change{{Path: ".trackers/z-nile/issues/f0001/f0001.md", Content: goodRule}}, onOrigin, read, roots, "", ruleOpts); err != nil {
		t.Fatalf("valid open rule refused: %v", err)
	}
	badRules := map[string]string{
		"edits frontmatter":   strings.Replace(goodRule, "risk: normal", "risk: easy", 1),
		"edits problem":       strings.Replace(goodRule, "- P", "- P2", 1),
		"deletes bullet":      strings.Replace(baseOpen, "- F1: question\n", "  Ruled (user, 2026-12-14): accepted\n", 1),
		"adds two lines":      goodRule + "  Ruled (user, 2026-12-14): extra\n",
		"non-ruled line":      baseOpen + "  Just a comment\n",
		"no-op":               baseOpen,
	}
	for name, content := range badRules {
		if err := publish.ValidateChanges([]publish.Change{{Path: ".trackers/z-nile/issues/f0001/f0001.md", Content: content}}, onOrigin, read, roots, "", ruleOpts); err == nil {
			t.Errorf("ValidateOpenRule unexpectedly accepted %s", name)
		}
	}

	// F6: Fenced ## Open to the human inside ## Design must never be editable.
	fencedDoc := "---\nid: f0001\ntype: feature\ntitle: T\nslug: t\nraft: \ndepends_on: []\ntributary: alpha\ndesign: draft\nrisk: normal\nstatus: new-a-b-c\n---\n\n# f0001\n\n## Design\n\x60\x60\x60markdown\n## Open to the human\n- F1: example in fence\n\x60\x60\x60\n\n## Open to the human\n- F2: real open bullet\n"
	readFenced := func(p string) (string, bool, error) {
		if p == ".trackers/z-nile/issues/f0001/f0001.md" {
			return fencedDoc, true, nil
		}
		return "", false, nil
	}
	badFenceEdit := strings.Replace(fencedDoc, "- F1: example in fence\n", "- F1: example in fence\n  Ruled (user, 2026-12-14): hacked\n", 1)
	if err := publish.ValidateChanges([]publish.Change{{Path: ".trackers/z-nile/issues/f0001/f0001.md", Content: badFenceEdit}}, onOrigin, readFenced, roots, "", ruleOpts); err == nil {
		t.Errorf("ValidateOpenRule unexpectedly accepted edit inside fenced ## Open to the human block")
	}

	// F6: Bullet with - (a) / - (b) option sub-items accepts Ruled after sub-items.
	subItemDoc := "---\nid: f0001\ntype: feature\ntitle: T\nslug: t\nraft: \ndepends_on: []\ntributary: alpha\ndesign: draft\nrisk: normal\nstatus: new-a-b-c\n---\n\n# f0001\n\n## Open to the human\n- F1: pick one\n  - (a) first\n  - (b) second\n"
	readSub := func(p string) (string, bool, error) {
		if p == ".trackers/z-nile/issues/f0001/f0001.md" {
			return subItemDoc, true, nil
		}
		return "", false, nil
	}
	goodSubRule := subItemDoc + "  Ruled (user, 2026-12-14): (a) first\n"
	if err := publish.ValidateChanges([]publish.Change{{Path: ".trackers/z-nile/issues/f0001/f0001.md", Content: goodSubRule}}, onOrigin, readSub, roots, "", ruleOpts); err != nil {
		t.Errorf("ValidateOpenRule refused valid ruling after - (a)/- (b) sub-items: %v", err)
	}

	// F6: Duplicate bullet IDs under ## Open to the human must fail closed.
	dupDoc := "---\nid: f0001\ntype: feature\ntitle: T\nslug: t\nraft: \ndepends_on: []\ntributary: alpha\ndesign: draft\nrisk: normal\nstatus: new-a-b-c\n---\n\n# f0001\n\n## Open to the human\n- F1: first copy\n- F1: second copy\n"
	readDup := func(p string) (string, bool, error) {
		if p == ".trackers/z-nile/issues/f0001/f0001.md" {
			return dupDoc, true, nil
		}
		return "", false, nil
	}
	badDupRule := strings.Replace(dupDoc, "- F1: first copy\n", "- F1: first copy\n  Ruled (user, 2026-12-14): pick\n", 1)
	if err := publish.ValidateChanges([]publish.Change{{Path: ".trackers/z-nile/issues/f0001/f0001.md", Content: badDupRule}}, onOrigin, readDup, roots, "", ruleOpts); err == nil {
		t.Errorf("ValidateOpenRule unexpectedly accepted duplicate bullet ID")
	}

	triageOpts := publish.GuardOptions{
		ValidateTriageDoc: func(_, _, existing, content string) error {
			return ruletriage.ValidatePublishTriageDoc(existing, content)
		},
	}
	goodTriage := strings.Replace(baseOpen, "risk: normal", "risk: risky", 1)
	if err := publish.ValidateChanges([]publish.Change{{Path: ".trackers/z-nile/issues/f0001/f0001.md", Content: goodTriage}}, onOrigin, read, roots, "", triageOpts); err != nil {
		t.Fatalf("valid triage refused: %v", err)
	}
	badTriages := map[string]string{
		"edits body":        strings.Replace(goodTriage, "- P", "- Tampered", 1),
		"edits title":       strings.Replace(goodTriage, "title: T", "title: Hacked", 1),
		"edits design":      strings.Replace(goodTriage, "design: draft", "design: ready", 1),
		"edits status":      strings.Replace(goodTriage, "status: new-a-b-c", "status: prepared-a-b-c", 1),
		"edits raft":        strings.Replace(goodTriage, "raft: ", "raft: R0001", 1),
		"invalid risk":      strings.Replace(baseOpen, "risk: normal", "risk: extreme", 1),
		"no-op":             baseOpen,
	}
	for name, content := range badTriages {
		if err := publish.ValidateChanges([]publish.Change{{Path: ".trackers/z-nile/issues/f0001/f0001.md", Content: content}}, onOrigin, read, roots, "", triageOpts); err == nil {
			t.Errorf("ValidateTriageDoc unexpectedly accepted %s", name)
		}
	}

	// F3: ValidateTriageDoc fails closed on rafted docs and on raising risk from easy short-note when design: ready.
	raftedDoc := strings.Replace(baseOpen, "raft: ", "raft: R0002", 1)
	readRafted := func(p string) (string, bool, error) {
		if p == ".trackers/z-nile/issues/f0001/f0001.md" {
			return raftedDoc, true, nil
		}
		return "", false, nil
	}
	if err := publish.ValidateChanges([]publish.Change{{Path: ".trackers/z-nile/issues/f0001/f0001.md", Content: strings.Replace(raftedDoc, "risk: normal", "risk: risky", 1)}}, onOrigin, readRafted, roots, "", triageOpts); err == nil {
		t.Errorf("ValidateTriageDoc unexpectedly accepted triage on rafted ticket")
	}
	easyReadyDoc := "---\nid: f0001\ntype: feature\ntitle: T\nslug: t\nraft: \ndepends_on: []\ntributary: alpha\ndesign: ready\nrisk: easy\nstatus: prepared-a-b-c\n---\n\n# f0001\n\n## Design\n\n### Short note\n- Problem: P\n"
	readEasyReady := func(p string) (string, bool, error) {
		if p == ".trackers/z-nile/issues/f0001/f0001.md" {
			return easyReadyDoc, true, nil
		}
		return "", false, nil
	}
	if err := publish.ValidateChanges([]publish.Change{{Path: ".trackers/z-nile/issues/f0001/f0001.md", Content: strings.Replace(easyReadyDoc, "risk: easy", "risk: normal", 1)}}, onOrigin, readEasyReady, roots, "", triageOpts); err == nil {
		t.Errorf("ValidateTriageDoc unexpectedly accepted raising easy short-note design: ready ticket to normal")
	}
}
`
	overlayTestFile := filepath.Join(overlayDir, "f0564_guard_refusals_test.go")
	writeFileAC2(t, overlayTestFile, guardTestSrc, 0o644)
	overlayJSON, _ := json.Marshal(map[string]any{
		"Replace": map[string]string{
			filepath.Join(goRoot, "internal", "publish", "f0564_guard_refusals_test.go"): overlayTestFile,
		},
	})
	overlayFile := filepath.Join(overlayDir, "overlay.json")
	writeFileAC2(t, overlayFile, string(overlayJSON), 0o644)
	code, out, errb := runCmdAC2(t, goRoot, env, "", "go", "test", "-v", "-count=1", "-overlay", overlayFile, "-run", "^TestF0564PublishGuardRefusals$", "./internal/publish")
	if code != 0 {
		t.Fatalf("publish guard negative refusal overlay suite failed (exit %d):\nstdout:\n%s\nstderr:\n%s", code, out, errb)
	}
}
