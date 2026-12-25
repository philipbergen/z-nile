package f0690_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

var (
	znBinary string
	znBuild  error
)

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "f0690-zn-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "f0690: mktemp: %v\n", err)
		os.Exit(2)
	}
	defer os.RemoveAll(tmp)
	goDir := os.Getenv("F0690_GO_DIR")
	if goDir == "" {
		fmt.Fprintln(os.Stderr, "f0690: F0690_GO_DIR is not set")
		os.Exit(2)
	}
	znBinary = filepath.Join(tmp, "zn")
	cmd := exec.Command("go", "build", "-o", znBinary, "./cmd/zn")
	cmd.Dir = goDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		znBuild = fmt.Errorf("go build ./cmd/zn: %w\n%s", err, string(out))
		fmt.Fprintf(os.Stderr, "f0690: %v\n", znBuild)
		os.Exit(2)
	}
	os.Exit(m.Run())
}

const (
	rootRel    = ".trackers/z-nile"
	ownerName  = "Owner"
	ownerEmail = "owner@example.invalid"
	hostAName  = "HostA"
	hostAEmail = "hosta@example.invalid"
	fenceStub  = "pickman_guarded() { echo unguarded; }\n"
	fenceGuard = "pickman_guarded() { echo guarded; }\n"
	checkSh    = "#!/usr/bin/env bash\n" +
		"echo ok\n"
	specFile = "--!strict\nlocal t = require(\"@tests/lib/t\")\nreturn t.spec(\"hold\", function(it)\n\tit(\"holds\", function()\n\t\tt.expect(true).toBe(true)\n\tend)\nend)\n"
)

func normContract(s string) string {
	n := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if n != "" && !strings.HasSuffix(n, "\n") {
		n += "\n"
	}
	return n
}

func contractBody(text, heading string) string {
	lines := strings.Split(normContract(text), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	target := "## " + heading
	start := -1
	for i, l := range lines {
		if l == target {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	var acc []string
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		acc = append(acc, lines[i])
	}
	return strings.Join(acc, "\n")
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func canonCheckShContract(s string) string {
	n := normContract(s)
	n = strings.ReplaceAll(n, "/issues/active/", "/issues/")
	n = strings.ReplaceAll(n, "/issues/done/", "/issues/")
	n = strings.ReplaceAll(n, "/rafts/active/", "/rafts/")
	n = strings.ReplaceAll(n, "/rafts/done/", "/rafts/")
	return n
}

var (
	contractDeclReF0690 = regexp.MustCompile(`(?m)\bcontractHeads\s*=\s*\[\]string\{([^}]*)\}`)
	contractHeadReF0690 = regexp.MustCompile(`"([^"]+)"`)
)

func contractHeadsF0690() []string {
	goDir := os.Getenv("F0690_GO_DIR")
	if goDir == "" {
		panic("f0690: F0690_GO_DIR is not set")
	}
	p := filepath.Join(goDir, "internal", "trackerfmt", "contract.go")
	raw, err := os.ReadFile(p)
	if err != nil {
		panic(fmt.Sprintf("f0690: read %s: %v", p, err))
	}
	m := contractDeclReF0690.FindStringSubmatch(string(raw))
	if m == nil {
		panic(fmt.Sprintf("f0690: contractHeads declaration missing in %s", p))
	}
	matches := contractHeadReF0690.FindAllStringSubmatch(m[1], -1)
	heads := make([]string, 0, len(matches))
	for _, hm := range matches {
		heads = append(heads, hm[1])
	}
	if len(heads) == 0 {
		panic(fmt.Sprintf("f0690: contractHeads declaration empty in %s", p))
	}
	return heads
}

func explainerHTML(id, doc, checkText, specName, specText, guessesText string) string {
	heads := contractHeadsF0690()
	var chunks []string
	for _, h := range heads {
		chunks = append(chunks, "## "+h+"\n"+contractBody(doc, h))
	}
	parts := map[string]string{
		"design":   normContract(strings.Join(chunks, "\n")),
		"check.sh": canonCheckShContract(checkText),
	}
	if strings.TrimSpace(guessesText) != "" {
		parts["guesses"] = normContract(guessesText)
	}
	if specName != "" {
		parts[specName] = normContract(specText)
	}
	rank := func(name string) int {
		switch name {
		case "design":
			return 0
		case "check.sh":
			return 1
		case "guesses":
			return 2
		case "risk":
			return 3
		default:
			return 4
		}
	}
	names := make([]string, 0, len(parts))
	for k := range parts {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		if ri, rj := rank(names[i]), rank(names[j]); ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
	var hashChunks []string
	for _, k := range names {
		v := parts[k]
		hashChunks = append(hashChunks, fmt.Sprintf("%s\n%d\n%s", k, len(v), v))
	}
	hash := sha256Hex(strings.Join(hashChunks, "\n"))
	return fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="%s"><title>%s</title></head><body>
<section id="idea"><p>Test fixture approval page.</p></section>
<section id="before"><svg viewBox="0 0 10 10"><rect width="4" height="4"/></svg></section>
<section id="changes"><p>No touched modules listed in fixture doc.</p></section>
<section id="after"><svg viewBox="0 0 10 10"><circle r="3"/></svg></section>
<section id="choices"><div class="choice"><ul class="pros"><li>simple</li></ul><ul class="cons"><li>fixture only</li></ul></div></section>
</body></html>
`, hash, id)
}

func hasExplainer() bool {
	return exec.Command(znBinary, "explain", "--help").Run() == nil
}

func preApproval(when, who, doc, checkText, specName, specText string) string {
	heads := contractHeadsF0690()
	var chunks []string
	for _, h := range heads {
		chunks = append(chunks, "## "+h+"\n"+contractBody(doc, h))
	}
	parts := map[string]string{
		"design":   normContract(strings.Join(chunks, "\n")),
		"check.sh": canonCheckShContract(checkText),
	}
	if specName != "" {
		parts[specName] = normContract(specText)
	}
	rank := func(name string) int {
		switch name {
		case "design":
			return 0
		case "check.sh":
			return 1
		case "guesses":
			return 2
		case "risk":
			return 3
		default:
			return 4
		}
	}
	names := make([]string, 0, len(parts))
	for k := range parts {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		if ri, rj := rank(names[i]), rank(names[j]); ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
	var hashChunks, partCells []string
	for _, k := range names {
		v := parts[k]
		hashChunks = append(hashChunks, fmt.Sprintf("%s\n%d\n%s", k, len(v), v))
		partCells = append(partCells, k+"="+sha256Hex(v))
	}
	hash := sha256Hex(strings.Join(hashChunks, "\n"))
	return fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n%s\t%s\t%s\t%s\n", when, who, hash, strings.Join(partCells, ";"))
}

func seedProvenance(id string) string {
	return fmt.Sprintf("# Provenance: %s\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-19 00:00 | confirmed | human:%s | - |\n", id, ownerName)
}

func issueDoc(id, raft, design, status, solution, extraOpen string) string {
	open := ""
	if extraOpen != "" {
		open = "\n## Open to the human\n" + extraOpen + "\n"
	}
	return fmt.Sprintf(`---
id: %s
type: chore
title: Hold %s
slug: hold-%s
raft: %s
depends_on: []
emergent: false
design: %s
created: 2026-12-19
status: %s
---

# %s: Hold %s

## Problem
Need approval on origin layer.

## Solution
%s

## Design
Keep contract stable.

## Acceptance criteria
- AC1: holds.

## Test plan
hold.spec.luau :: holds -> AC1
%s`, id, id, id, raft, design, status, id, id, solution, open)
}

func emergentDoc(id, raft, design, status, solution, extraOpen string) string {
	return strings.Replace(issueDoc(id, raft, design, status, solution, extraOpen), "emergent: false", "emergent: true", 1)
}

func raftDoc(raft, issues, status string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: Raft %s
slug: raft-%s
single: true
issues: [%s]
design: ready
created: 2026-12-19
status: %s
---

# %s: Raft %s

## Theme
Hold contract.
`, raft, raft, raft, issues, status, raft, raft)
}

type fixture struct {
	t       *testing.T
	base    string
	origin  string
	hostA   string
	hostB   string
	shimDir string
	pushLog string
	realGit string
}

func stripStepBinPath(pathEnv string) string {
	var keep []string
	for _, seg := range filepath.SplitList(pathEnv) {
		norm := filepath.ToSlash(filepath.Clean(seg))
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		keep = append(keep, seg)
	}
	return strings.Join(keep, string(os.PathListSeparator))
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	if znBuild != nil {
		t.Fatal(znBuild)
	}
	cleanPath := stripStepBinPath(os.Getenv("PATH"))
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git not found: %v", err)
	}
	if strings.HasSuffix(filepath.ToSlash(filepath.Clean(filepath.Dir(realGit))), "/z-nile/bin") {
		for _, seg := range filepath.SplitList(cleanPath) {
			cand := filepath.Join(seg, "git")
			if st, statErr := os.Stat(cand); statErr == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				realGit = cand
				break
			}
		}
	}
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	hostA := filepath.Join(base, "hostA")
	hostB := filepath.Join(base, "hostB")
	shimDir := filepath.Join(base, "shim")
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		t:       t,
		base:    base,
		origin:  origin,
		hostA:   hostA,
		hostB:   hostB,
		shimDir: shimDir,
		pushLog: filepath.Join(base, "push.log"),
		realGit: realGit,
	}
	f.writeShim("")
	for _, name := range []string{"open", "xdg-open"} {
		if err := os.WriteFile(filepath.Join(shimDir, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.gitRaw(base, "init", "--bare", "-q", "-b", "main", origin)
	f.gitRaw(base, "clone", "-q", origin, hostA)
	f.gitRaw(hostA, "config", "user.name", hostAName)
	f.gitRaw(hostA, "config", "user.email", hostAEmail)
	f.write(hostA, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write(hostA, "z-nile/lib/fence.sh", fenceStub)
	f.write(hostA, "z-nile/hold.txt", "seed\n")

	c1Doc := issueDoc("c0001", "R0001", "ready", "active-amber-finch", "Record hash.", "")
	f.write(hostA, rootRel+"/rafts/active/R0001/R0001.md", raftDoc("R0001", "c0001", "active-amber-finch"))
	f.write(hostA, rootRel+"/rafts/active/R0001/check.sh", checkSh)
	f.write(hostA, rootRel+"/issues/active/c0001/c0001.md", c1Doc)
	f.write(hostA, rootRel+"/issues/active/c0001/check.sh", checkSh)
	f.write(hostA, rootRel+"/issues/active/c0001/acceptance/hold.spec.luau", specFile)
	f.write(hostA, rootRel+"/issues/active/c0001/explainer.html", explainerHTML("c0001", c1Doc, checkSh, "hold.spec.luau", specFile, ""))
	// Seed a valid pre-code approval and provenance row on origin/main so chooseActive cannot short-circuit on main.holds().
	f.write(hostA, rootRel+"/issues/active/c0001/approval.md", preApproval("2026-12-19T00:00:00Z", ownerName, c1Doc, checkSh, "hold.spec.luau", specFile))
	f.write(hostA, rootRel+"/issues/active/c0001/provenance.md", seedProvenance("c0001"))
	f.gitRaw(hostA, "add", "-A")
	f.gitRaw(hostA, "commit", "-q", "-m", "tracker: ready R0001 c0001\n\nLands: approved\n")
	f.gitRaw(hostA, "push", "-q", "-u", "origin", "main")

	// hostB clones origin BEFORE hostA creates/pushes the layer branch, proving zn approve fetches origin before load().
	f.gitRaw(base, "clone", "-q", origin, hostB)
	f.gitRaw(hostB, "config", "user.name", ownerName)
	f.gitRaw(hostB, "config", "user.email", ownerEmail)

	// hostA creates finished layer R0001/1/c0001 and adds a valid post-finish build guess modifying c0001's contract.
	f.gitRaw(hostA, "checkout", "-q", "-b", "R0001/1/c0001")
	f.write(hostA, "z-nile/hold.txt", "done\n")
	f.gitRaw(hostA, "add", "z-nile/hold.txt")
	f.gitRaw(hostA, "commit", "-q", "-m", "c0001: Hold c0001")
	g1Text := "# guesses\n- G1 (build, 2026-12-19): format. Chose: table row. Why: matches provenance.\n"
	f.write(hostA, rootRel+"/issues/active/c0001/guesses.md", g1Text)
	if hasExplainer() {
		f.write(hostA, rootRel+"/issues/active/c0001/explainer.html", explainerHTML("c0001", c1Doc, checkSh, "hold.spec.luau", specFile, g1Text))
	}
	f.gitRaw(hostA, "add", "-A")
	f.gitRaw(hostA, "commit", "-q", "-m", "record build guess")
	f.gitRaw(hostA, "push", "-q", "-u", "origin", "R0001/1/c0001")

	return f
}

func (f *fixture) writeShim(beforePushScript string) {
	f.t.Helper()
	shim := fmt.Sprintf(`#!/usr/bin/env bash
if [[ "${1:-}" == "push" ]]; then
  printf 'PUSH %%s\n' "$*" >> %q
%s
fi
exec %q "$@"
`, f.pushLog, beforePushScript, f.realGit)
	path := filepath.Join(f.shimDir, "git")
	if err := os.WriteFile(path, []byte(shim), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) write(dir, rel, content string) {
	f.t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) gitRaw(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command(f.realGit, args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv(stripStepBinPath(os.Getenv("PATH")), map[string]string{
		"GIT_AUTHOR_NAME":     hostAName,
		"GIT_AUTHOR_EMAIL":    hostAEmail,
		"GIT_COMMITTER_NAME":  hostAName,
		"GIT_COMMITTER_EMAIL": hostAEmail,
	})
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) gitShow(dir, spec string) (string, bool) {
	cmd := exec.Command(f.realGit, "show", spec)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}

func cleanEnv(basePath string, overrides map[string]string) []string {
	drop := map[string]bool{
		"ZN_TOP":                 true,
		"ZN_CWD":                 true,
		"ZN_CLI":                 true,
		"ZN_ACTOR":               true,
		"ZN_REAL_GIT":            true,
		"ZN_REAL_GH":             true,
		"ZN_AGENT_GH_TOKEN":      true,
		"ZN_DISPATCH":            true,
		"ZN_DISPATCHER_PID":      true,
		"ZN_DISPATCH_CLI":        true,
		"ZN_DISPATCH_DIR":        true,
		"ZN_DISPATCH_HOME":       true,
		"ZN_APPROVE_SESSION":     true,
		"ZN_APPROVE_RUN":         true,
		"ZN_HEADLESS":            true,
		"ZN_PUBLISH_BROKER":      true,
		"ZN_PUBLISH_TOKEN":       true,
		"ZN_STAGE_DIR":           true,
		"ZN_STAGE_ROOT":          true,
		"ZN_LIVE_DIR":            true,
		"CLAUDECODE":             true,
		"AI_AGENT":               true,
		"CURSOR_AGENT":           true,
		"GROK_SESSION_ID":        true,
		"CLAUDE_CODE_SESSION_ID": true,
		"KIMI_SESSION_ID":        true,
		"KIMI_CODE_SESSION_ID":   true,
		"ANTIGRAVITY_AGENT":      true,
		"PICKMAN_PUBLISH":        true,
	}
	env := make([]string, 0, len(os.Environ())+len(overrides)+4)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] || k == "PATH" || k == "ZN_LIVE" {
			continue
		}
		if _, ok := overrides[k]; ok {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+basePath, "ZN_LIVE=off")
	for k, v := range overrides {
		env = append(env, k+"="+v)
	}
	return env
}

func (f *fixture) runZn(dir string, tty bool, extra map[string]string, args ...string) (int, string) {
	f.t.Helper()
	path := f.shimDir + ":" + stripStepBinPath(os.Getenv("PATH"))
	merged := map[string]string{"ZN_LAUNCHER_TOP": dir, "ZN_TOP": dir, "ZN_CWD": ""}
	for k, v := range extra {
		merged[k] = v
	}
	env := cleanEnv(path, merged)
	var cmd *exec.Cmd
	if tty {
		quoted := []string{znBinary}
		for _, a := range args {
			quoted = append(quoted, shellQuote(a))
		}
		line := fmt.Sprintf(`%s; echo "zn-exit=$?"`, strings.Join(quoted, " "))
		if runtime.GOOS == "darwin" {
			cmd = exec.Command("sh", "-c", fmt.Sprintf(`(printf "y\ny\ny\n"; sleep 2) | script -q /dev/null sh -c %s`, shellQuote(line)))
		} else {
			cmd = exec.Command("sh", "-c", fmt.Sprintf(`printf "y\ny\ny\n" | script -q -c %s /dev/null`, shellQuote(line)))
		}
	} else {
		cmd = exec.Command(znBinary, args...)
	}
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	text := string(out)
	if tty {
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(strings.TrimRight(line, "\r"))
			if codeStr, ok := strings.CutPrefix(line, "zn-exit="); ok {
				var code int
				_, _ = fmt.Sscanf(codeStr, "%d", &code)
				return code, text
			}
		}
		f.t.Fatalf("tty wrapper missing zn-exit marker for %v:\n%s", args, text)
	}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), text
		}
		f.t.Fatalf("zn %v failed to start: %v", args, err)
	}
	return 0, text
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func (f *fixture) assertNoForcePush() {
	f.t.Helper()
	raw, err := os.ReadFile(f.pushLog)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		for _, tok := range fields[1:] {
			if tok == "--force" || tok == "-f" || strings.HasPrefix(tok, "--force-with-lease") || strings.HasPrefix(tok, "+") {
				f.t.Fatalf("forbidden force push detected: %q", line)
			}
		}
	}
}

func (f *fixture) pushAttempts() int {
	raw, err := os.ReadFile(f.pushLog)
	if err != nil {
		return 0
	}
	count := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "PUSH ") {
			count++
		}
	}
	return count
}

func (f *fixture) clearPushLog() {
	_ = os.Remove(f.pushLog)
}

func TestF0690AC1_ModifiedContractOnOriginLayer(t *testing.T) {
	t.Parallel()
	t.Run("appends approval and provenance on origin layer without manual fetch", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		headBefore := f.gitRaw(f.hostB, "rev-parse", "HEAD")

		code, out := f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code != 0 {
			t.Fatalf("approve c0001 exited %d:\n%s", code, out)
		}
		if !strings.Contains(out, "origin/R0001/1/c0001") {
			t.Fatalf("expected output to name origin/R0001/1/c0001:\n%s", out)
		}
		if got := f.gitRaw(f.hostB, "rev-parse", "HEAD"); got != headBefore {
			t.Fatalf("hostB HEAD moved from %s to %s", headBefore, got)
		}
		if status := f.gitRaw(f.hostB, "status", "--porcelain"); status != "" {
			t.Fatalf("hostB working tree dirty: %q", status)
		}
		subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "refs/heads/R0001/1/c0001")
		if subj != "tracker: approve c0001" {
			t.Fatalf("top commit subject = %q, want %q", subj, "tracker: approve c0001")
		}
		files := f.gitRaw(f.origin, "show", "--name-only", "--format=", "refs/heads/R0001/1/c0001")
		wantFiles := rootRel + "/issues/active/c0001/approval.md\n" + rootRel + "/issues/active/c0001/provenance.md"
		if files != wantFiles {
			t.Fatalf("approval commit files = %q, want %q", files, wantFiles)
		}
		app, ok := f.gitShow(f.origin, "refs/heads/R0001/1/c0001:"+rootRel+"/issues/active/c0001/approval.md")
		if !ok {
			t.Fatalf("approval.md missing on origin")
		}
		appLines := strings.Split(strings.TrimSpace(app), "\n")
		if len(appLines) != 4 || !strings.HasPrefix(appLines[2], "2026-12-19T00:00:00Z\t") || !strings.Contains(appLines[3], "\t"+ownerName+"\t") {
			t.Fatalf("approval.md did not preserve row 1 and append row 2:\n%s", app)
		}
		prov, ok := f.gitShow(f.origin, "refs/heads/R0001/1/c0001:"+rootRel+"/issues/active/c0001/provenance.md")
		if !ok || !strings.Contains(prov, "| confirmed | human:"+ownerName+" | - |") || !strings.Contains(prov, "| approved | human:"+ownerName+" | design=") {
			t.Fatalf("provenance.md did not preserve confirmed row and append approved row:\n%s", prov)
		}
		if strings.Index(prov, "| confirmed |") > strings.Index(prov, "| approved |") {
			t.Fatalf("provenance.md rows out of order:\n%s", prov)
		}
		originTip := f.gitRaw(f.origin, "rev-parse", "refs/heads/R0001/1/c0001")
		if tracking := f.gitRaw(f.hostB, "rev-parse", "refs/remotes/origin/R0001/1/c0001"); tracking != originTip {
			t.Fatalf("hostB tracking ref %s != origin %s", tracking, originTip)
		}
		// Second run sees the approval already recorded on origin/R0001/1/c0001.
		code2, out2 := f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code2 != 0 || !strings.Contains(out2, "is approved in origin/R0001/1/c0001") {
			t.Fatalf("second approve exited %d:\n%s", code2, out2)
		}
		// hostA fetches and sees the layer stays finished in `./zn stack`.
		f.gitRaw(f.hostA, "fetch", "-q", "origin")
		f.gitRaw(f.hostA, "merge", "-q", "--ff-only", "origin/R0001/1/c0001")
		sc, sout := f.runZn(f.hostA, false, nil, "stack", "R0001")
		if sc != 0 || !strings.Contains(sout, "R0001/1/c0001 c0001 finished") {
			t.Fatalf("stack R0001 exited %d:\n%s", sc, sout)
		}
		f.assertNoForcePush()
	})

	t.Run("unmodified pre-approved item reports already approved with zero pushes", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.gitRaw(f.hostA, "checkout", "-q", "main")
		c3Doc := issueDoc("c0003", "R0001", "ready", "active-amber-finch", "Unmodified.", "")
		f.write(f.hostA, rootRel+"/issues/active/c0003/c0003.md", c3Doc)
		f.write(f.hostA, rootRel+"/issues/active/c0003/check.sh", checkSh)
		f.write(f.hostA, rootRel+"/issues/active/c0003/explainer.html", explainerHTML("c0003", c3Doc, checkSh, "", "", ""))
		f.write(f.hostA, rootRel+"/issues/active/c0003/approval.md", preApproval("2026-12-19T00:00:00Z", ownerName, c3Doc, checkSh, "", ""))
		f.write(f.hostA, rootRel+"/issues/active/c0003/provenance.md", seedProvenance("c0003"))
		f.gitRaw(f.hostA, "add", "-A")
		f.gitRaw(f.hostA, "commit", "-q", "-m", "add unmodified c0003")
		f.gitRaw(f.hostA, "push", "-q", "origin", "main")
		f.gitRaw(f.hostA, "checkout", "-q", "R0001/1/c0001")
		f.gitRaw(f.hostA, "merge", "-q", "--no-edit", "main")
		f.gitRaw(f.hostA, "push", "-q", "origin", "R0001/1/c0001")

		f.clearPushLog()
		code, out := f.runZn(f.hostB, true, nil, "approve", "c0003")
		if code != 0 || !strings.Contains(out, "c0003 is already approved on origin/main") {
			t.Fatalf("expected already approved on origin/main, got %d:\n%s", code, out)
		}
		if f.pushAttempts() != 0 {
			t.Fatalf("expected 0 pushes, got %d", f.pushAttempts())
		}
	})

	t.Run("Rule R1 local raft worktree takes precedence over origin layer", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		wt := filepath.Join(f.hostB, ".worktree", "R0001")
		f.gitRaw(f.hostB, "fetch", "-q", "origin")
		f.gitRaw(f.hostB, "worktree", "add", "-q", "-b", "R0001/1/c0001", wt, "origin/R0001/1/c0001")
		code, out := f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code != 0 || !strings.Contains(out, ".worktree/R0001") || strings.Contains(out, "on origin/R0001/1/c0001") {
			t.Fatalf("expected local worktree precedence, got %d:\n%s", code, out)
		}
		f.assertNoForcePush()
	})
}

func TestF0690AC2_EmergentItemAndSharedGuards(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// Add emergent draft c0002 ONLY on origin/R0001/1/c0001 (absent from origin/main).
	// Note: hostB does NOT manually fetch; zn approve must fetch origin before load().
	f.write(f.hostA, rootRel+"/issues/active/c0002/c0002.md", emergentDoc("c0002", "R0001", "draft", "active-amber-finch", "Emergent.", ""))
	f.write(f.hostA, rootRel+"/issues/active/c0002/check.sh", checkSh)
	f.gitRaw(f.hostA, "add", "-A")
	f.gitRaw(f.hostA, "commit", "-q", "-m", "add emergent draft c0002")
	f.gitRaw(f.hostA, "push", "-q", "origin", "R0001/1/c0001")

	// refuseAgent checks.
	if code, out := f.runZn(f.hostB, false, nil, "approve", "c0002"); code == 0 || !strings.Contains(out, "without a terminal") {
		t.Fatalf("expected non-TTY refusal, got %d:\n%s", code, out)
	}
	if code, out := f.runZn(f.hostB, true, map[string]string{"ZN_DISPATCH": "1"}, "approve", "c0002"); code == 0 || !strings.Contains(out, "ZN_DISPATCH") {
		t.Fatalf("expected ZN_DISPATCH refusal, got %d:\n%s", code, out)
	}
	if code, out := f.runZn(f.hostB, true, map[string]string{"CLAUDECODE": "1"}, "approve", "c0002"); code == 0 || !strings.Contains(out, "CLAUDECODE") {
		t.Fatalf("expected CLAUDECODE refusal, got %d:\n%s", code, out)
	}

	// approvable: draft refused.
	if code, out := f.runZn(f.hostB, true, nil, "approve", "c0002"); code == 0 || !strings.Contains(out, "not design: ready") {
		t.Fatalf("expected draft refusal, got %d:\n%s", code, out)
	}
	// approvable: unruled open-list bullet refused.
	f.write(f.hostA, rootRel+"/issues/active/c0002/c0002.md", emergentDoc("c0002", "R0001", "ready", "active-amber-finch", "Emergent.", "- F1: unresolved?"))
	f.gitRaw(f.hostA, "add", "-A")
	f.gitRaw(f.hostA, "commit", "-q", "-m", "c0002 open bullet")
	f.gitRaw(f.hostA, "push", "-q", "origin", "R0001/1/c0001")
	if code, out := f.runZn(f.hostB, true, nil, "approve", "c0002"); code == 0 || !strings.Contains(out, "unruled open-list bullet") {
		t.Fatalf("expected open-bullet refusal, got %d:\n%s", code, out)
	}
	// approvable: GuessedProblem naming missing G9 refused.
	f.write(f.hostA, rootRel+"/issues/active/c0002/c0002.md", emergentDoc("c0002", "R0001", "ready", "active-amber-finch", "Emergent.", "- F1: unresolved?\n  Guessed (agent, 2026-12-19): G9"))
	f.gitRaw(f.hostA, "add", "-A")
	f.gitRaw(f.hostA, "commit", "-q", "-m", "c0002 missing guess G9")
	f.gitRaw(f.hostA, "push", "-q", "origin", "R0001/1/c0001")
	if code, out := f.runZn(f.hostB, true, nil, "approve", "c0002"); code == 0 || !strings.Contains(out, "not in c0002's guesses.md") {
		t.Fatalf("expected GuessedProblem refusal for missing G9, got %d:\n%s", code, out)
	}
	// approvable: missing check.sh refused.
	f.write(f.hostA, rootRel+"/issues/active/c0002/c0002.md", emergentDoc("c0002", "R0001", "ready", "active-amber-finch", "Emergent.", ""))
	f.gitRaw(f.hostA, "add", rootRel+"/issues/active/c0002/c0002.md")
	f.gitRaw(f.hostA, "rm", "-q", rootRel+"/issues/active/c0002/check.sh")
	f.gitRaw(f.hostA, "commit", "-q", "-m", "c0002 drop check.sh")
	f.gitRaw(f.hostA, "push", "-q", "origin", "R0001/1/c0001")
	if code, out := f.runZn(f.hostB, true, nil, "approve", "c0002"); code == 0 || !strings.Contains(out, "no check.sh") {
		t.Fatalf("expected missing check.sh refusal, got %d:\n%s", code, out)
	}
	// Valid emergent c0002 approved on origin/R0001/1/c0001 (approval.md + provenance.md + second-run sayPushed).
	c2Doc := emergentDoc("c0002", "R0001", "ready", "active-amber-finch", "Emergent.", "")
	f.write(f.hostA, rootRel+"/issues/active/c0002/check.sh", checkSh)
	f.write(f.hostA, rootRel+"/issues/active/c0002/explainer.html", explainerHTML("c0002", c2Doc, checkSh, "", "", ""))
	f.gitRaw(f.hostA, "add", "-A")
	f.gitRaw(f.hostA, "commit", "-q", "-m", "c0002 restore check.sh")
	f.gitRaw(f.hostA, "push", "-q", "origin", "R0001/1/c0001")
	if code, out := f.runZn(f.hostB, true, nil, "approve", "c0002"); code != 0 {
		t.Fatalf("expected emergent c0002 approval to succeed, got %d:\n%s", code, out)
	}
	if _, ok := f.gitShow(f.origin, "refs/heads/R0001/1/c0001:"+rootRel+"/issues/active/c0002/approval.md"); !ok {
		t.Fatalf("origin missing c0002 approval.md")
	}
	if prov, ok := f.gitShow(f.origin, "refs/heads/R0001/1/c0001:"+rootRel+"/issues/active/c0002/provenance.md"); !ok || !strings.Contains(prov, "| approved | human:"+ownerName+" | design=") {
		t.Fatalf("origin missing c0002 provenance.md approved row:\n%s", prov)
	}
	if code, out := f.runZn(f.hostB, true, nil, "approve", "c0002"); code != 0 || !strings.Contains(out, "c0002 is approved in origin/R0001/1/c0001: it lands with R0001") {
		t.Fatalf("expected second-run sayPushed with raft R0001, got %d:\n%s", code, out)
	}

	// GuessesDroppedProblem: dropped/altered G1 refused, extended G1+G2 accepted.
	f.gitRaw(f.hostA, "checkout", "-q", "main")
	f.write(f.hostA, rootRel+"/issues/active/c0001/guesses.md",
		"# guesses\n- G1 (design, 2026-12-19): format. Chose: table row. Why: matches provenance.\n")
	f.gitRaw(f.hostA, "add", rootRel+"/issues/active/c0001/guesses.md")
	f.gitRaw(f.hostA, "commit", "-q", "-m", "seed main guess G1")
	f.gitRaw(f.hostA, "push", "-q", "origin", "main")
	if code, out := f.runZn(f.hostB, true, nil, "approve", "c0001"); code == 0 || !strings.Contains(out, "no longer holds G1") {
		t.Fatalf("expected dropped-guess refusal on c0001, got %d:\n%s", code, out)
	}
	f.gitRaw(f.hostA, "checkout", "-q", "R0001/1/c0001")
	f.gitRaw(f.hostA, "pull", "-q", "--ff-only", "origin", "R0001/1/c0001")
	g12Text := "# guesses\n- G1 (design, 2026-12-19): format. Chose: table row. Why: matches provenance.\n- G2 (build, 2026-12-19): retry. Chose: three tries. Why: bounded.\n"
	f.write(f.hostA, rootRel+"/issues/active/c0001/guesses.md", g12Text)
	if hasExplainer() {
		c1Doc := issueDoc("c0001", "R0001", "ready", "active-amber-finch", "Record hash.", "")
		f.write(f.hostA, rootRel+"/issues/active/c0001/explainer.html", explainerHTML("c0001", c1Doc, checkSh, "hold.spec.luau", specFile, g12Text))
		f.gitRaw(f.hostA, "add", rootRel+"/issues/active/c0001/explainer.html")
	}
	f.gitRaw(f.hostA, "add", rootRel+"/issues/active/c0001/guesses.md")
	f.gitRaw(f.hostA, "commit", "-q", "-m", "extend guesses G1+G2")
	f.gitRaw(f.hostA, "push", "-q", "origin", "R0001/1/c0001")
	if code, out := f.runZn(f.hostB, true, nil, "approve", "c0001"); code != 0 {
		t.Fatalf("expected extended guesses G1+G2 to succeed, got %d:\n%s", code, out)
	}
	f.assertNoForcePush()
}

func TestF0690AC3_NonFastForwardRetry(t *testing.T) {
	t.Parallel()
	t.Run("retries when contract hash is unchanged", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		flag := filepath.Join(f.base, "raced-benign")
		before := fmt.Sprintf(`if [[ ! -f %q ]]; then
  touch %q
  printf 'benign note\n' >> %q
  %q -C %q add z-nile/note.txt
  %q -C %q -c user.name=HostA -c user.email=hosta@example.invalid commit -q -m "concurrent benign commit"
  %q -C %q push -q origin R0001/1/c0001
fi`, flag, flag, filepath.Join(f.hostA, "z-nile/note.txt"), f.realGit, f.hostA, f.realGit, f.hostA, f.realGit, f.hostA)
		f.writeShim(before)

		code, out := f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code != 0 {
			t.Fatalf("expected retry to succeed, got %d:\n%s", code, out)
		}
		if f.pushAttempts() != 2 {
			t.Fatalf("push attempts = %d, want 2", f.pushAttempts())
		}
		parentSubj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "refs/heads/R0001/1/c0001^")
		if parentSubj != "concurrent benign commit" {
			t.Fatalf("concurrent commit lost: parent subject = %q", parentSubj)
		}
		f.assertNoForcePush()
	})

	t.Run("succeeds idempotently when concurrent identical approval landed", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		flag := filepath.Join(f.base, "raced-same-approval")
		c1Doc := issueDoc("c0001", "R0001", "ready", "active-amber-finch", "Record hash.", "")
		g1 := "# guesses\n- G1 (build, 2026-12-19): format. Chose: table row. Why: matches provenance.\n"
		sameApp := preApproval("2026-12-19T00:00:00Z", ownerName, c1Doc, checkSh, "hold.spec.luau", specFile)
		// Compute exact row matching c1Doc + checkSh + hold.spec.luau + guesses.md.
		heads := contractHeadsF0690()
		secParts := make([]string, 0, len(heads))
		for _, h := range heads {
			secParts = append(secParts, "## "+h+"\n"+contractBody(c1Doc, h))
		}
		parts := map[string]string{
			"design":         normContract(strings.Join(secParts, "\n")),
			"check.sh":       normContract(checkSh),
			"guesses":        normContract(g1),
			"hold.spec.luau": normContract(specFile),
		}
		order := []string{"design", "check.sh", "guesses", "hold.spec.luau"}
		var hc, pc []string
		for _, k := range order {
			hc = append(hc, fmt.Sprintf("%s\n%d\n%s", k, len(parts[k]), parts[k]))
			pc = append(pc, k+"="+sha256Hex(parts[k]))
		}
		row2 := fmt.Sprintf("2026-12-19T01:00:00Z\tOther\t%s\t%s\n", sha256Hex(strings.Join(hc, "\n")), strings.Join(pc, ";"))
		appFile := filepath.Join(f.hostA, rootRel, "issues/active/c0001/approval.md")
		appContent := sameApp + row2
		before := fmt.Sprintf(`if [[ ! -f %q ]]; then
  touch %q
  cat > %q <<'EOF'
%sEOF
  %q -C %q add %q
  %q -C %q -c user.name=Other -c user.email=other@example.invalid commit -q -m "tracker: approve c0001"
  %q -C %q push -q origin R0001/1/c0001
fi`, flag, flag, appFile, appContent, f.realGit, f.hostA, rootRel+"/issues/active/c0001/approval.md", f.realGit, f.hostA, f.realGit, f.hostA)
		f.writeShim(before)

		code, out := f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code != 0 || !strings.Contains(out, "already approved") {
			t.Fatalf("expected idempotent already-approved exit 0, got %d:\n%s", code, out)
		}
		if f.pushAttempts() != 1 {
			t.Fatalf("push attempts = %d, want 1", f.pushAttempts())
		}
		f.assertNoForcePush()
	})

	t.Run("refuses immediately when contract hash changed", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		flag := filepath.Join(f.base, "raced-contract")
		docPath := filepath.Join(f.hostA, rootRel, "issues/active/c0001/c0001.md")
		before := fmt.Sprintf(`if [[ ! -f %q ]]; then
  touch %q
  python3 -c 'import pathlib,sys; p=pathlib.Path(sys.argv[1]); s=p.read_text(); assert "Record hash." in s; p.write_text(s.replace("Record hash.","Updated solution detail.",1))' %q
  %q -C %q add %q
  %q -C %q -c user.name=HostA -c user.email=hosta@example.invalid commit -q -m "contract changed"
  %q -C %q push -q origin R0001/1/c0001
fi`, flag, flag, docPath, f.realGit, f.hostA, rootRel+"/issues/active/c0001/c0001.md", f.realGit, f.hostA, f.realGit, f.hostA)
		f.writeShim(before)

		code, out := f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code == 0 || !strings.Contains(out, "contract changed") {
			t.Fatalf("expected contract-changed refusal, got %d:\n%s", code, out)
		}
		if f.pushAttempts() != 1 {
			t.Fatalf("push attempts = %d, want 1 (must not retry after contract change)", f.pushAttempts())
		}
		if subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "refs/heads/R0001/1/c0001"); subj != "contract changed" {
			t.Fatalf("origin tip moved unexpectedly: %q", subj)
		}
		f.assertNoForcePush()
	})

	t.Run("refuses on retry when raft left active on origin/main", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		flag := filepath.Join(f.base, "raced-raft-stopped")
		before := fmt.Sprintf(`if [[ ! -f %q ]]; then
  touch %q
  %q -C %q checkout -q main
  mkdir -p %q
  %q -C %q mv %q %q
  %q -C %q -c user.name=HostA -c user.email=hosta@example.invalid commit -q -m "tracker: stop R0001"
  %q -C %q push -q origin main
  %q -C %q checkout -q R0001/1/c0001
  printf 'benign note\n' >> %q
  %q -C %q add z-nile/note.txt
  %q -C %q -c user.name=HostA -c user.email=hosta@example.invalid commit -q -m "race after stop"
  %q -C %q push -q origin R0001/1/c0001
fi`,
			flag, flag,
			f.realGit, f.hostA,
			filepath.Join(f.hostA, rootRel, "rafts/R0001"),
			f.realGit, f.hostA, rootRel+"/rafts/active/R0001/R0001.md", rootRel+"/rafts/R0001/R0001.md",
			f.realGit, f.hostA,
			f.realGit, f.hostA,
			f.realGit, f.hostA,
			filepath.Join(f.hostA, "z-nile/note.txt"),
			f.realGit, f.hostA,
			f.realGit, f.hostA,
			f.realGit, f.hostA,
		)
		f.writeShim(before)

		code, out := f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code == 0 || !strings.Contains(out, "not active on origin/main") {
			t.Fatalf("expected non-active raft refusal on retry, got %d:\n%s", code, out)
		}
		if f.pushAttempts() != 1 {
			t.Fatalf("push attempts = %d, want 1", f.pushAttempts())
		}
		f.assertNoForcePush()
	})

	t.Run("refuses on retry when a higher layer appeared on origin", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		flag := filepath.Join(f.base, "raced-higher-layer")
		before := fmt.Sprintf(`if [[ ! -f %q ]]; then
  touch %q
  printf 'benign note\n' >> %q
  %q -C %q add z-nile/note.txt
  %q -C %q -c user.name=HostA -c user.email=hosta@example.invalid commit -q -m "race layer1"
  %q -C %q push -q origin R0001/1/c0001
  %q -C %q checkout -q -b R0001/2/c0002
  %q -C %q push -q origin R0001/2/c0002
fi`,
			flag, flag,
			filepath.Join(f.hostA, "z-nile/note.txt"),
			f.realGit, f.hostA,
			f.realGit, f.hostA,
			f.realGit, f.hostA,
			f.realGit, f.hostA,
			f.realGit, f.hostA,
		)
		f.writeShim(before)

		code, out := f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code == 0 || !strings.Contains(out, "no longer the top layer") {
			t.Fatalf("expected higher-layer refusal on retry, got %d:\n%s", code, out)
		}
		if f.pushAttempts() != 1 {
			t.Fatalf("push attempts = %d, want 1", f.pushAttempts())
		}
		f.assertNoForcePush()
	})

	t.Run("fails loudly after 3 non-fast-forward attempts", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		cnt := filepath.Join(f.base, "race-count")
		note := filepath.Join(f.hostA, "z-nile/note.txt")
		before := fmt.Sprintf(`n=0
[[ -f %q ]] && n=$(cat %q)
n=$((n + 1))
echo "$n" > %q
printf 'race %%d\n' "$n" >> %q
%q -C %q add z-nile/note.txt
%q -C %q -c user.name=HostA -c user.email=hosta@example.invalid commit -q -m "race $n"
%q -C %q push -q origin R0001/1/c0001`, cnt, cnt, cnt, note, f.realGit, f.hostA, f.realGit, f.hostA, f.realGit, f.hostA)
		f.writeShim(before)

		code, out := f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code == 0 || !strings.Contains(out, "non-fast-forward after 3 tries") {
			t.Fatalf("expected 3-try non-FF refusal, got %d:\n%s", code, out)
		}
		if f.pushAttempts() != 3 {
			t.Fatalf("push attempts = %d, want 3", f.pushAttempts())
		}
		f.assertNoForcePush()
	})
}

func TestF0690AC4_FailLoudlyNoOfflineFallback(t *testing.T) {
	t.Parallel()
	t.Run("publishing disabled, --publish, hideRefs, and deleted remote branch", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		// PICKMAN_PUBLISH=0 fails loudly with no pending-approve ref and no --publish hint.
		code, out := f.runZn(f.hostB, true, map[string]string{"PICKMAN_PUBLISH": "0"}, "approve", "c0001")
		if code == 0 || !strings.Contains(out, "publishing is off") || strings.Contains(out, "--publish") {
			t.Fatalf("expected loud publishing-off refusal with no --publish hint, got %d:\n%s", code, out)
		}
		checkNoPending := func(label string) {
			t.Helper()
			ref := exec.Command(f.realGit, "rev-parse", "-q", "--verify", "refs/zn/pending-approve/c0001")
			ref.Dir = f.hostB
			if err := ref.Run(); err == nil {
				t.Fatalf("unexpected pending-approve ref created (%s)", label)
			}
		}
		checkNoPending("PICKMAN_PUBLISH=0")
		// --publish fails loudly with no pending-approve fallback.
		if code, out := f.runZn(f.hostB, true, nil, "approve", "c0001", "--publish"); code == 0 || !strings.Contains(out, "has no recorded approval to publish") {
			t.Fatalf("expected --publish refusal, got %d:\n%s", code, out)
		}
		// Non-FF-unrelated push rejection (receive.hideRefs) fails on attempt 1 without retry or pending ref.
		f.gitRaw(f.origin, "config", "receive.hideRefs", "refs/heads/R0001/1/c0001")
		f.clearPushLog()
		code, out = f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code == 0 || !strings.Contains(out, "failed to push approval to origin/R0001/1/c0001") {
			t.Fatalf("expected loud push failure, got %d:\n%s", code, out)
		}
		if f.pushAttempts() != 1 {
			t.Fatalf("push attempts = %d, want 1 (must not retry unrelated push failure)", f.pushAttempts())
		}
		checkNoPending("receive.hideRefs")
		// Deleted remote branch fails loudly and is never re-created by push.
		f.gitRaw(f.origin, "config", "--unset", "receive.hideRefs")
		f.gitRaw(f.hostB, "fetch", "-q", "origin")
		f.gitRaw(f.origin, "branch", "-D", "R0001/1/c0001")
		f.clearPushLog()
		code, out = f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code == 0 {
			t.Fatalf("expected deleted remote branch to refuse, got:\n%s", out)
		}
		if f.pushAttempts() != 0 {
			t.Fatalf("expected 0 push attempts for deleted remote branch, got %d", f.pushAttempts())
		}
		chk := exec.Command(f.realGit, "show-ref", "--verify", "--quiet", "refs/heads/R0001/1/c0001")
		chk.Dir = f.origin
		if err := chk.Run(); err == nil {
			t.Fatalf("deleted branch refs/heads/R0001/1/c0001 was re-created on origin")
		}
		f.assertNoForcePush()
	})

	t.Run("guarded fence reports publishing is off with no pending ref", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.write(f.hostB, "z-nile/lib/fence.sh", fenceGuard)
		code, out := f.runZn(f.hostB, true, nil, "approve", "c0001")
		if code == 0 || !strings.Contains(out, "publishing is off") || strings.Contains(out, "--publish") {
			t.Fatalf("expected loud guarded refusal with no --publish hint, got %d:\n%s", code, out)
		}
		ref := exec.Command(f.realGit, "rev-parse", "-q", "--verify", "refs/zn/pending-approve/c0001")
		ref.Dir = f.hostB
		if err := ref.Run(); err == nil {
			t.Fatalf("unexpected pending-approve ref created when guarded")
		}
	})
}

func TestF0690AC5_WalkDiscoveryAndEligibility(t *testing.T) {
	t.Parallel()
	t.Run("synced host discovers active origin layers and excludes stale rafts", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		// Add emergent ready c0002 and emergent draft c0004 ONLY on origin/R0001/1/c0001.
		f.write(f.hostA, rootRel+"/issues/active/c0002/c0002.md", emergentDoc("c0002", "R0001", "ready", "active-amber-finch", "Emergent.", ""))
		f.write(f.hostA, rootRel+"/issues/active/c0002/check.sh", checkSh)
		f.write(f.hostA, rootRel+"/issues/active/c0004/c0004.md", emergentDoc("c0004", "R0001", "draft", "active-amber-finch", "Draft emergent.", ""))
		f.write(f.hostA, rootRel+"/issues/active/c0004/check.sh", checkSh)
		f.gitRaw(f.hostA, "add", "-A")
		f.gitRaw(f.hostA, "commit", "-q", "-m", "add emergent ready c0002 and draft c0004")
		f.gitRaw(f.hostA, "push", "-q", "origin", "R0001/1/c0001")

		// Add stale/done/backlog/missing raft branches that must NEVER be eligible.
		f.gitRaw(f.hostA, "checkout", "-q", "main")
		f.write(f.hostA, rootRel+"/rafts/done/R0002/R0002.md", raftDoc("R0002", "c0010", "done-amber-finch"))
		f.write(f.hostA, rootRel+"/rafts/R0003/R0003.md", raftDoc("R0003", "c0011", "prepared-amber-finch"))
		f.gitRaw(f.hostA, "add", "-A")
		f.gitRaw(f.hostA, "commit", "-q", "-m", "seed done R0002 and backlog R0003")
		f.gitRaw(f.hostA, "push", "-q", "origin", "main")
		for _, spec := range []struct{ raft, id string }{
			{"R0002", "c0010"},
			{"R0003", "c0011"},
			{"R0004", "c0012"},
		} {
			f.gitRaw(f.hostA, "checkout", "-q", "-b", spec.raft+"/1/"+spec.id, "main")
			f.write(f.hostA, rootRel+"/issues/active/"+spec.id+"/"+spec.id+".md", issueDoc(spec.id, spec.raft, "ready", "active-amber-finch", "Stale.", ""))
			f.write(f.hostA, rootRel+"/issues/active/"+spec.id+"/check.sh", checkSh)
			f.gitRaw(f.hostA, "add", "-A")
			f.gitRaw(f.hostA, "commit", "-q", "-m", "stale "+spec.id)
			f.gitRaw(f.hostA, "push", "-q", "origin", spec.raft+"/1/"+spec.id)
		}
		f.gitRaw(f.hostB, "pull", "-q", "--ff-only", "origin", "main")

		// Direct approval refused for all non-active rafts.
		for _, id := range []string{"c0010", "c0011", "c0012"} {
			if code, out := f.runZn(f.hostB, true, nil, "approve", id); code == 0 {
				t.Fatalf("expected non-active raft item %s to be refused, got:\n%s", id, out)
			}
		}

		// --walk --queue discovers c0001 and c0002 on origin/R0001/1/c0001 (without manual fetch), counts draft c0004, and excludes c0010/c0011/c0012.
		code, out := f.runZn(f.hostB, false, nil, "approve", "--queue")
		if code != 0 {
			t.Fatalf("approve --queue exited %d:\n%s", code, out)
		}
		if !strings.Contains(out, "c0001") || !strings.Contains(out, "c0002") || !strings.Contains(out, "1 still being worked") {
			t.Fatalf("queue missing c0001, c0002, or draft count 1:\n%s", out)
		}
		for _, excluded := range []string{"c0010", "c0011", "c0012"} {
			if strings.Contains(out, excluded) {
				t.Fatalf("queue leaked non-active raft item %s:\n%s", excluded, out)
			}
		}
		var runID string
		for _, line := range strings.Split(out, "\n") {
			if rest, ok := strings.CutPrefix(line, "approval run "); ok {
				runID, _, _ = strings.Cut(rest, ":")
			}
		}
		if runID == "" {
			t.Fatalf("could not parse run id from:\n%s", out)
		}
		briefBytes, err := os.ReadFile(filepath.Join(f.hostB, ".cache/approve", runID, "brief.md"))
		if err != nil {
			t.Fatal(err)
		}
		brief := string(briefBytes)
		if !strings.Contains(brief, "read from: origin/R0001/1/c0001") || !strings.Contains(brief, "table row") {
			t.Fatalf("brief missing origin-layer source or guess text:\n%s", brief)
		}

		// Write rulings and apply from hostB (no local raft worktree).
		if code, rOut := f.runZn(f.hostB, false, nil, "approve", "--ruling", runID, "c0001", "approve"); code != 0 {
			t.Fatalf("ruling c0001 failed %d:\n%s", code, rOut)
		}
		if code, rOut := f.runZn(f.hostB, false, nil, "approve", "--ruling", runID, "c0002", "approve"); code != 0 {
			t.Fatalf("ruling c0002 failed %d:\n%s", code, rOut)
		}
		if code, aOut := f.runZn(f.hostB, true, nil, "approve", "--apply", runID); code != 0 || !strings.Contains(aOut, "2 approved") {
			t.Fatalf("apply failed %d:\n%s", code, aOut)
		}
		if _, ok := f.gitShow(f.origin, "refs/heads/R0001/1/c0001:"+rootRel+"/issues/active/c0001/approval.md"); !ok {
			t.Fatalf("origin missing c0001 approval.md after --apply")
		}
		if _, ok := f.gitShow(f.origin, "refs/heads/R0001/1/c0001:"+rootRel+"/issues/active/c0002/approval.md"); !ok {
			t.Fatalf("origin missing c0002 approval.md after --apply")
		}
		f.assertNoForcePush()
	})

	t.Run("unsynced host discovers and applies active origin layers without pulling main", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		// Create a brand-new hostC cloned from a backlog-only main before R0005 moved to active on origin/main.
		f.gitRaw(f.hostA, "checkout", "-q", "main")
		f.write(f.hostA, rootRel+"/rafts/R0005/R0005.md", raftDoc("R0005", "c0021", "prepared-amber-finch"))
		f.write(f.hostA, rootRel+"/issues/c0021/c0021.md", issueDoc("c0021", "R0005", "ready", "prepared-amber-finch", "Moved to active.", ""))
		f.write(f.hostA, rootRel+"/issues/c0021/check.sh", checkSh)
		f.gitRaw(f.hostA, "add", "-A")
		f.gitRaw(f.hostA, "commit", "-q", "-m", "seed backlog R0005 c0021")
		f.gitRaw(f.hostA, "push", "-q", "origin", "main")

		hostC := filepath.Join(f.base, "hostC")
		f.gitRaw(f.base, "clone", "-q", f.origin, hostC)
		f.gitRaw(hostC, "config", "user.name", ownerName)
		f.gitRaw(hostC, "config", "user.email", ownerEmail)

		// Now hostA readies R0005/c0021 on origin/main and adds emergent c0022 on origin/R0005/1/c0021.
		f.gitRaw(f.hostA, "mv", rootRel+"/rafts/R0005", rootRel+"/rafts/active/R0005")
		f.gitRaw(f.hostA, "mv", rootRel+"/issues/c0021", rootRel+"/issues/active/c0021")
		f.write(f.hostA, rootRel+"/rafts/active/R0005/R0005.md", raftDoc("R0005", "c0021", "active-amber-finch"))
		f.write(f.hostA, rootRel+"/issues/active/c0021/c0021.md", issueDoc("c0021", "R0005", "ready", "active-amber-finch", "Moved to active.", ""))
		f.gitRaw(f.hostA, "add", "-A")
		f.gitRaw(f.hostA, "commit", "-q", "-m", "tracker: ready R0005 c0021\n\nLands: approved\n")
		f.gitRaw(f.hostA, "push", "-q", "origin", "main")
		f.gitRaw(f.hostA, "checkout", "-q", "-b", "R0005/1/c0021")
		f.write(f.hostA, rootRel+"/issues/active/c0021/guesses.md", "# guesses\n- G1 (build, 2026-12-19): scope. Chose: active. Why: unsynced.\n")
		f.write(f.hostA, rootRel+"/issues/active/c0022/c0022.md", emergentDoc("c0022", "R0005", "ready", "active-amber-finch", "Emergent unsynced.", ""))
		f.write(f.hostA, rootRel+"/issues/active/c0022/check.sh", checkSh)
		f.gitRaw(f.hostA, "add", "-A")
		f.gitRaw(f.hostA, "commit", "-q", "-m", "layer R0005/1/c0021")
		f.gitRaw(f.hostA, "push", "-q", "origin", "R0005/1/c0021")

		// hostC does NOT pull main; --queue, --ruling, and --apply must still find c0021 and c0022 on origin/R0005/1/c0021.
		code, out := f.runZn(hostC, false, nil, "approve", "R0005", "--queue")
		if code != 0 || !strings.Contains(out, "c0021") || !strings.Contains(out, "c0022") {
			t.Fatalf("unsynced queue failed %d:\n%s", code, out)
		}
		var runID string
		for _, line := range strings.Split(out, "\n") {
			if rest, ok := strings.CutPrefix(line, "approval run "); ok {
				runID, _, _ = strings.Cut(rest, ":")
			}
		}
		if runID == "" {
			t.Fatalf("could not parse run id from:\n%s", out)
		}
		if code, rOut := f.runZn(hostC, false, nil, "approve", "--ruling", runID, "c0021", "approve"); code != 0 {
			t.Fatalf("unsynced ruling c0021 failed %d:\n%s", code, rOut)
		}
		if code, rOut := f.runZn(hostC, false, nil, "approve", "--ruling", runID, "c0022", "approve"); code != 0 {
			t.Fatalf("unsynced ruling c0022 failed %d:\n%s", code, rOut)
		}
		if code, aOut := f.runZn(hostC, true, nil, "approve", "--apply", runID); code != 0 || !strings.Contains(aOut, "2 approved") {
			t.Fatalf("unsynced apply failed %d:\n%s", code, aOut)
		}
		if _, ok := f.gitShow(f.origin, "refs/heads/R0005/1/c0021:"+rootRel+"/issues/active/c0021/approval.md"); !ok {
			t.Fatalf("origin missing c0021 approval.md after unsynced --apply")
		}
		if _, ok := f.gitShow(f.origin, "refs/heads/R0005/1/c0021:"+rootRel+"/issues/active/c0022/approval.md"); !ok {
			t.Fatalf("origin missing c0022 approval.md after unsynced --apply")
		}
		f.assertNoForcePush()
	})
}

func TestF0690AC6_NoForcePushFlags(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if code, out := f.runZn(f.hostB, true, nil, "approve", "c0001"); code != 0 {
		t.Fatalf("approve c0001 exited %d:\n%s", code, out)
	}
	if f.pushAttempts() == 0 {
		t.Fatalf("expected at least one push attempt")
	}
	f.assertNoForcePush()
}
