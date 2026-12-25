package f0709_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	rootRel    = ".trackers/z-nile"
	ownerName  = "Test Owner"
	ownerEmail = "owner@example.invalid"
	hostAName  = "Host A"
	hostAEmail = "hosta@example.invalid"
	checkSh    = "#!/usr/bin/env bash\necho ok\n"
	specFile   = "--!strict\nreturn {}\n"
	fenceStub  = "pickman_guarded() { echo unguarded; }\npickman_signal_jail() { shift; \"$@\"; }\n"
)

var (
	znBinary string
	znBuild  error
)

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "f0709-zn-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "f0709: mktemp: %v\n", err)
		os.Exit(2)
	}
	defer os.RemoveAll(tmp)
	goDir := os.Getenv("F0709_GO_DIR")
	if goDir == "" {
		fmt.Fprintln(os.Stderr, "f0709: F0709_GO_DIR is not set")
		os.Exit(2)
	}
	bin := filepath.Join(tmp, "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTELEMETRY=off")
	if out, berr := cmd.CombinedOutput(); berr != nil {
		znBuild = fmt.Errorf("go build ./cmd/zn: %v\n%s", berr, out)
		fmt.Fprintf(os.Stderr, "f0709: %v\n", znBuild)
		os.Exit(2)
	}
	znBinary = bin
	os.Exit(m.Run())
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func normalizeContractF0709(s string) string {
	n := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if n != "" && !strings.HasSuffix(n, "\n") {
		n += "\n"
	}
	return n
}

func canonCheckShF0709(s string) string {
	n := normalizeContractF0709(s)
	n = strings.ReplaceAll(n, "/issues/active/", "/issues/")
	n = strings.ReplaceAll(n, "/issues/done/", "/issues/")
	n = strings.ReplaceAll(n, "/rafts/active/", "/rafts/")
	n = strings.ReplaceAll(n, "/rafts/done/", "/rafts/")
	return n
}

func sectionBodyF0709(text, heading string) string {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	target := "## " + heading
	start := -1
	for i, line := range lines {
		if line == target {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	acc := make([]string, 0)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		acc = append(acc, lines[i])
	}
	return strings.Join(acc, "\n")
}

var (
	contractDeclReF0709 = regexp.MustCompile(`(?m)\bcontractHeads\s*=\s*\[\]string\{([^}]*)\}`)
	contractHeadReF0709 = regexp.MustCompile(`"([^"]+)"`)
)

func contractHeadsF0709() []string {
	goDir := os.Getenv("F0709_GO_DIR")
	if goDir == "" {
		panic("f0709: F0709_GO_DIR is not set")
	}
	p := filepath.Join(goDir, "internal", "trackerfmt", "contract.go")
	raw, err := os.ReadFile(p)
	if err != nil {
		panic(fmt.Sprintf("f0709: read %s: %v", p, err))
	}
	m := contractDeclReF0709.FindStringSubmatch(string(raw))
	if m == nil {
		panic(fmt.Sprintf("f0709: contractHeads declaration missing in %s", p))
	}
	matches := contractHeadReF0709.FindAllStringSubmatch(m[1], -1)
	heads := make([]string, 0, len(matches))
	for _, hm := range matches {
		heads = append(heads, hm[1])
	}
	if len(heads) == 0 {
		panic(fmt.Sprintf("f0709: contractHeads declaration empty in %s", p))
	}
	return heads
}

func explainerHTML(id, doc, checkText, specName, specText, guessesText string) string {
	normDoc := normalizeContractF0709(doc)
	heads := contractHeadsF0709()
	secParts := make([]string, 0, len(heads))
	for _, h := range heads {
		secParts = append(secParts, "## "+h+"\n"+sectionBodyF0709(normDoc, h))
	}
	design := normalizeContractF0709(strings.Join(secParts, "\n"))
	ck := canonCheckShF0709(checkText)
	chunks := []string{
		fmt.Sprintf("design\n%d\n%s", len(design), design),
		fmt.Sprintf("check.sh\n%d\n%s", len(ck), ck),
	}
	if g := normalizeContractF0709(guessesText); g != "" {
		chunks = append(chunks, fmt.Sprintf("guesses\n%d\n%s", len(g), g))
	}
	if specName != "" {
		v := normalizeContractF0709(specText)
		chunks = append(chunks, fmt.Sprintf("%s\n%d\n%s", specName, len(v), v))
	}
	hash := sha256Hex(strings.Join(chunks, "\n"))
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

func issueDoc(id, raft, design, status, solution, extraOpen string) string {
	open := "none"
	if extraOpen != "" {
		open = extraOpen
	}
	return fmt.Sprintf(`---
id: %s
type: chore
title: Item %s
slug: item-%s
raft: %s
depends_on: []
emergent: false
design: %s
created: 2026-12-19
status: %s
---

# %s: Item %s

## Problem
Need batch approval for %s.

## Solution
%s

## Design
Keep contract stable for %s.

## Acceptance criteria
- AC1: holds.

## Test plan
item.spec.luau :: holds -> AC1

## Open to the human
%s
`, id, id, id, raft, design, status, id, id, id, solution, id, open)
}

func emergentDoc(id, raft, design, status, solution string) string {
	return strings.Replace(issueDoc(id, raft, design, status, solution, ""), "emergent: false", "emergent: true", 1)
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

func seedProvenance(id string) string {
	return fmt.Sprintf("# Provenance: %s\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-19 00:00 | confirmed | human:%s | - |\n", id, ownerName)
}

func preApproval(when, who, doc, check, specName, specText string) string {
	parts := [][2]string{
		{"design", doc},
		{"check.sh", check},
		{"spec:" + specName, specText},
	}
	partCells := make([]string, 0, len(parts))
	hashChunks := make([]string, 0, len(parts))
	for _, p := range parts {
		h := sha256Hex(p[1])
		partCells = append(partCells, p[0]+"="+h)
		hashChunks = append(hashChunks, p[0]+"="+h)
	}
	hash := sha256Hex(strings.Join(hashChunks, "\n"))
	return fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n%s\t%s\t%s\t%s\n", when, who, hash, strings.Join(partCells, ";"))
}

func stripStepBinPath(raw string) string {
	parts := filepath.SplitList(raw)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(filepath.Clean(p)), "/z-nile/bin") {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func cleanEnv(basePath string, overrides map[string]string) []string {
	drop := map[string]bool{
		"ZN_DISPATCH":            true,
		"ZN_DISPATCH_CLI":        true,
		"ZN_DISPATCH_DIR":        true,
		"ZN_APPROVE_SESSION":     true,
		"ZN_APPROVE_IN":          true,
		"ZN_APPROVE_RUN":         true,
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

type fixture struct {
	t       *testing.T
	base    string
	origin  string
	hostA   string
	hostB   string
	shimDir string
	gitLog  string
	realGit string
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
		gitLog:  filepath.Join(base, "git.log"),
		realGit: realGit,
	}
	f.writeShim()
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
	f.gitRaw(hostA, "add", "-A")
	f.gitRaw(hostA, "commit", "-q", "-m", "seed repo")
	f.gitRaw(hostA, "push", "-q", "-u", "origin", "main")
	f.gitRaw(base, "clone", "-q", origin, hostB)
	f.gitRaw(hostB, "config", "user.name", ownerName)
	f.gitRaw(hostB, "config", "user.email", ownerEmail)
	return f
}

func (f *fixture) writeShim() {
	f.t.Helper()
	shim := fmt.Sprintf(`#!/usr/bin/env bash
args=("$@")
i=0
while ((i < ${#args[@]})); do
  case "${args[$i]}" in
    -C|-c|--git-dir|--work-tree) i=$((i+2)) ;;
    -*) i=$((i+1)) ;;
    *) break ;;
  esac
done
sub="${args[$i]:-}"
if [[ "$sub" == "fetch" || "$sub" == "push" ]]; then
  printf '%%s\n' "$sub ${args[*]:$((i+1))}" >> %q
fi
exec %q "$@"
`, f.gitLog, f.realGit)
	if err := os.WriteFile(filepath.Join(f.shimDir, "git"), []byte(shim), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) resetGitLog() {
	f.t.Helper()
	_ = os.Remove(f.gitLog)
}

func (f *fixture) gitLogLines() []string {
	raw, err := os.ReadFile(f.gitLog)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func (f *fixture) countLogPrefix(prefix string) int {
	n := 0
	for _, line := range f.gitLogLines() {
		if strings.HasPrefix(line, prefix) {
			n++
		}
	}
	return n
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

func (f *fixture) seedBacklogIssue(dir, id, design, solution, extraOpen string) {
	f.t.Helper()
	d := rootRel + "/issues/" + id
	doc := issueDoc(id, "", design, "prepared-a-b-c", solution, extraOpen)
	f.write(dir, d+"/"+id+".md", doc)
	f.write(dir, d+"/check.sh", checkSh)
	f.write(dir, d+"/acceptance/item.spec.luau", specFile)
	f.write(dir, d+"/provenance.md", seedProvenance(id))
	if design == "ready" {
		f.write(dir, d+"/explainer.html", explainerHTML(id, doc, checkSh, "item.spec.luau", specFile, ""))
	}
}

func (f *fixture) commitAndPush(dir, msg string) {
	f.t.Helper()
	f.gitRaw(dir, "add", "-A")
	f.gitRaw(dir, "commit", "-q", "-m", msg)
	f.gitRaw(dir, "push", "-q", "origin", "HEAD")
}

func (f *fixture) gitRaw(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command(f.realGit, args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv(stripStepBinPath(os.Getenv("PATH")), nil)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) gitShow(dir, rev, rel string) (string, bool) {
	cmd := exec.Command(f.realGit, "show", rev+":"+rel)
	cmd.Dir = dir
	cmd.Env = cleanEnv(stripStepBinPath(os.Getenv("PATH")), nil)
	out, err := cmd.Output()
	return string(out), err == nil
}

func (f *fixture) refSHA(dir, ref string) string {
	cmd := exec.Command(f.realGit, "rev-parse", "-q", "--verify", ref)
	cmd.Dir = dir
	cmd.Env = cleanEnv(stripStepBinPath(os.Getenv("PATH")), nil)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) runZn(dir string, tty bool, extra map[string]string, args ...string) (int, string, string) {
	f.t.Helper()
	path := f.shimDir + ":" + stripStepBinPath(os.Getenv("PATH"))
	merged := map[string]string{"ZN_LAUNCHER_TOP": dir, "ZN_TOP": dir, "ZN_CWD": ""}
	for k, v := range extra {
		merged[k] = v
	}
	env := cleanEnv(path, merged)
	if !tty {
		cmd := exec.Command(znBinary, args...)
		cmd.Dir = dir
		cmd.Env = env
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		code := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				f.t.Fatalf("exec zn %v: %v", args, err)
			}
		}
		return code, stdout.String(), stderr.String()
	}
	outFile := filepath.Join(f.base, "zn-stdout")
	errFile := filepath.Join(f.base, "zn-stderr")
	_ = os.Remove(outFile)
	_ = os.Remove(errFile)
	py := `import errno, fcntl, os, pty, select, subprocess, sys, termios
out_path, err_path = sys.argv[1], sys.argv[2]
argv = sys.argv[3:]
master, slave = pty.openpty()
def setup_ctty():
    os.setsid()
    fcntl.ioctl(slave, termios.TIOCSCTTY, 0)
chunks = []
tail = b""
try:
    with open(err_path, "wb") as err_f:
        proc = subprocess.Popen(argv, stdin=slave, stdout=slave, stderr=err_f, preexec_fn=setup_ctty, close_fds=True)
        os.close(slave)
        slave = -1
        while True:
            r, _, _ = select.select([master], [], [], 0.1)
            if r:
                try:
                    data = os.read(master, 65536)
                except OSError as e:
                    if e.errno == errno.EIO:
                        break
                    raise
                if not data:
                    break
                chunks.append(data)
                tail = (tail + data)[-128:]
                while b"? [y/N]" in tail:
                    os.write(master, b"y\n")
                    idx = tail.find(b"? [y/N]")
                    tail = tail[idx + len(b"? [y/N]"):]
            elif proc.poll() is not None:
                while True:
                    try:
                        data = os.read(master, 65536)
                    except OSError:
                        break
                    if not data:
                        break
                    chunks.append(data)
                break
        rc = proc.wait()
finally:
    if slave >= 0:
        os.close(slave)
    os.close(master)
with open(out_path, "wb") as out_f:
    out_f.write(b"".join(chunks).replace(b"\r\n", b"\n"))
sys.exit(rc)
`
	pyArgs := append([]string{"-c", py, outFile, errFile, znBinary}, args...)
	cmd := exec.Command("python3", pyArgs...)
	cmd.Dir = dir
	cmd.Env = env
	code := 0
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("tty exec zn %v: %v", args, err)
		}
	}
	so, _ := os.ReadFile(outFile)
	se, _ := os.ReadFile(errFile)
	return code, string(so), string(se)
}

func (f *fixture) seedActiveOriginLayer(raft, id, emergentID string) {
	f.t.Helper()
	issues := id
	if emergentID != "" {
		issues = id + ", " + emergentID
	}
	doc1 := issueDoc(id, raft, "ready", "active-a-b-c", "Base "+id+".", "")
	f.write(f.hostA, rootRel+"/rafts/active/"+raft+"/"+raft+".md", raftDoc(raft, issues, "active-a-b-c"))
	f.write(f.hostA, rootRel+"/rafts/active/"+raft+"/check.sh", checkSh)
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/"+id+".md", doc1)
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/check.sh", checkSh)
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/acceptance/item.spec.luau", specFile)
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/explainer.html", explainerHTML(id, doc1, checkSh, "item.spec.luau", specFile, ""))
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/approval.md", preApproval("2026-12-19T00:00:00Z", ownerName, doc1, checkSh, "item.spec.luau", specFile))
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/provenance.md", seedProvenance(id))
	f.commitAndPush(f.hostA, "tracker: ready "+raft+" "+id)

	f.gitRaw(f.hostA, "checkout", "-q", "-b", raft+"/1/"+id)
	f.write(f.hostA, "z-nile/"+raft+".txt", "done\n")
	f.gitRaw(f.hostA, "add", "z-nile/"+raft+".txt")
	f.gitRaw(f.hostA, "commit", "-q", "-m", id+": build "+id)
	gText := "# guesses\n- G1 (build, 2026-12-19): opt. Chose: a. Why: clear.\n"
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/guesses.md", gText)
	if hasExplainer() {
		f.write(f.hostA, rootRel+"/issues/active/"+id+"/explainer.html", explainerHTML(id, doc1, checkSh, "item.spec.luau", specFile, gText))
	}
	if emergentID != "" {
		ed := rootRel + "/issues/active/" + emergentID
		eDoc := emergentDoc(emergentID, raft, "ready", "active-a-b-c", "Fix "+emergentID+".")
		f.write(f.hostA, ed+"/"+emergentID+".md", eDoc)
		f.write(f.hostA, ed+"/check.sh", checkSh)
		f.write(f.hostA, ed+"/acceptance/item.spec.luau", specFile)
		f.write(f.hostA, ed+"/explainer.html", explainerHTML(emergentID, eDoc, checkSh, "item.spec.luau", specFile, ""))
		f.write(f.hostA, ed+"/provenance.md", seedProvenance(emergentID))
	}
	f.gitRaw(f.hostA, "add", "-A")
	f.gitRaw(f.hostA, "commit", "-q", "-m", "post-finish updates for "+raft)
	f.gitRaw(f.hostA, "push", "-q", "-u", "origin", raft+"/1/"+id)
	f.gitRaw(f.hostA, "checkout", "-q", "main")
}

func TestF0709AC1_GuardsDedupeInvalidAndSingleFetch(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedBacklogIssue(f.hostA, "c0001", "ready", "One.", "")
	f.seedBacklogIssue(f.hostA, "c0002", "ready", "Two.", "")
	f.seedBacklogIssue(f.hostA, "c0003", "ready", "Three.", "")
	f.commitAndPush(f.hostA, "seed c0001 c0002 c0003")

	// Guards: non-TTY, ZN_DISPATCH, ZN_APPROVE_SESSION, AgentMarkers refuse once without fetching.
	f.resetGitLog()
	if code, _, se := f.runZn(f.hostB, false, nil, "approve", "c0001", "c0002"); code == 0 || !strings.Contains(se, "without a terminal") {
		t.Fatalf("non-TTY batch: exit %d stderr=%q", code, se)
	}
	if code, _, se := f.runZn(f.hostB, true, map[string]string{"ZN_DISPATCH": "1"}, "approve", "c0001", "c0002"); code == 0 || !strings.Contains(se, "ZN_DISPATCH") {
		t.Fatalf("ZN_DISPATCH batch: exit %d stderr=%q", code, se)
	}
	if code, _, se := f.runZn(f.hostB, true, map[string]string{"ZN_APPROVE_SESSION": "20261219T000000Z-aaaa"}, "approve", "c0001", "c0002"); code == 0 || !strings.Contains(se, "ZN_APPROVE_SESSION") {
		t.Fatalf("ZN_APPROVE_SESSION batch: exit %d stderr=%q", code, se)
	}
	if code, _, se := f.runZn(f.hostB, true, map[string]string{"CLAUDE_CODE_SESSION_ID": "abc"}, "approve", "c0001", "c0002"); code == 0 || !strings.Contains(se, "CLAUDE_CODE_SESSION_ID") {
		t.Fatalf("AgentMarkers batch: exit %d stderr=%q", code, se)
	}
	if got := f.countLogPrefix("fetch "); got != 0 {
		t.Fatalf("refused batch runs fetched %d times, want 0:\n%v", got, f.gitLogLines())
	}

	// Non-issue ID mixed with issue ID is refused before fetching or approving anything.
	before := f.refSHA(f.origin, "refs/heads/main")
	f.resetGitLog()
	if code, _, se := f.runZn(f.hostB, true, nil, "approve", "c0001", "R0001"); code == 0 || !strings.Contains(se, "R0001") {
		t.Fatalf("mixed issue+raft: exit %d stderr=%q", code, se)
	}
	if f.refSHA(f.origin, "refs/heads/main") != before || f.countLogPrefix("fetch ") != 0 {
		t.Fatalf("invalid batch touched origin or fetched: %v", f.gitLogLines())
	}

	// Dedupe preserving first-seen order and single fetch of origin/main across 3 tickets.
	f.resetGitLog()
	code, so, se := f.runZn(f.hostB, true, nil, "approve", "c0003", "c0001", "c0003", "c0002", "c0001")
	if code != 0 {
		t.Fatalf("batch approve exit %d\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "main"); subj != "tracker: approve c0003 c0001 c0002" {
		t.Fatalf("subject = %q, want %q", subj, "tracker: approve c0003 c0001 c0002")
	}
	if got := f.countLogPrefix("fetch -q origin main"); got != 1 {
		t.Fatalf("backlog batch called upfront fetch %d times, want 1:\n%v", got, f.gitLogLines())
	}
	if got := f.countLogPrefix("fetch "); got > 4 {
		t.Fatalf("backlog batch called fetch %d times (should stay constant, <= 4):\n%v", got, f.gitLogLines())
	}

	// Duplicate resolving to one ID delegates cleanly to single-ID behavior.
	f2 := newFixture(t)
	f2.seedBacklogIssue(f2.hostA, "c0010", "ready", "Solo dup.", "")
	f2.commitAndPush(f2.hostA, "seed c0010")
	code, so, se = f2.runZn(f2.hostB, true, nil, "approve", "c0010", "c0010")
	if code != 0 {
		t.Fatalf("dup-single exit %d\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if subj := f2.gitRaw(f2.origin, "log", "-1", "--format=%s", "main"); subj != "tracker: approve c0010" {
		t.Fatalf("dup-single subject = %q, want %q", subj, "tracker: approve c0010")
	}
}

func TestF0709AC2_MainBatchCommitAndNineIssueFormat(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ids := []string{"c0001", "c0002", "c0003", "c0004", "c0005", "c0006", "c0007", "c0008", "c0009"}
	for _, id := range ids {
		f.seedBacklogIssue(f.hostA, id, "ready", "Sol "+id+".", "")
	}
	f.commitAndPush(f.hostA, "seed 9 issues")
	beforeCount := f.gitRaw(f.origin, "rev-list", "--count", "main")

	code, so, se := f.runZn(f.hostB, true, nil, append([]string{"approve"}, ids...)...)
	if code != 0 {
		t.Fatalf("9-issue approve exit %d\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	afterCount := f.gitRaw(f.origin, "rev-list", "--count", "main")
	if beforeCount == afterCount {
		t.Fatalf("origin/main did not advance")
	}
	// Exactly one new commit on origin/main.
	parent := f.gitRaw(f.origin, "rev-parse", "main~1")
	if parent != f.gitRaw(f.hostA, "rev-parse", "HEAD") {
		t.Fatalf("expected exactly 1 commit added on origin/main")
	}
	subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "main")
	body := f.gitRaw(f.origin, "log", "-1", "--format=%b", "main")
	if subj != "tracker: approve 9 issues" {
		t.Fatalf("subject = %q, want %q", subj, "tracker: approve 9 issues")
	}
	for _, id := range ids {
		if !strings.Contains(body, id) {
			t.Errorf("commit body missing %s:\n%s", id, body)
		}
		if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/"+id+"/approval.md"); !ok {
			t.Errorf("missing approval.md for %s on origin/main", id)
		}
		if prov, ok := f.gitShow(f.origin, "main", rootRel+"/issues/"+id+"/provenance.md"); !ok || !strings.Contains(prov, "| approved | human:"+ownerName+" | design=") {
			t.Errorf("missing approved provenance row for %s:\n%s", id, prov)
		}
	}
	// Main checkout brought up once and no .worktree/.approve-* created.
	if f.refSHA(f.hostB, "HEAD") != f.refSHA(f.origin, "refs/heads/main") {
		t.Fatalf("hostB HEAD was not fast-forwarded to origin/main")
	}
	if ents, err := os.ReadDir(filepath.Join(f.hostB, ".worktree")); err == nil && len(ents) > 0 {
		t.Fatalf("batch approve on origin/main created worktree entries: %v", ents)
	}
	if code, _, se := f.runZn(f.hostB, false, nil, append([]string{"approve", "--check"}, ids...)...); code != 0 {
		t.Fatalf("--check right after batch approve failed (%d):\n%s", code, se)
	}
}

func TestF0709AC3_PartialFailureAndPendingPublishFallback(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedBacklogIssue(f.hostA, "c0001", "ready", "Good 1.", "")
	f.seedBacklogIssue(f.hostA, "c0002", "ready", "Bad bullet.", "- F1: open. Answer: none. Decision: pick.")
	f.seedBacklogIssue(f.hostA, "c0003", "ready", "Good 3.", "")
	f.seedBacklogIssue(f.hostA, "c0004", "ready", "Bad prov.", "")
	f.write(f.hostA, rootRel+"/issues/c0004/provenance.md", "corrupt provenance\n")
	f.commitAndPush(f.hostA, "seed mixed batch")

	before := f.refSHA(f.origin, "refs/heads/main")
	code, so, se := f.runZn(f.hostB, true, nil, "approve", "c0001", "c0002", "c0003", "c0004")
	if code != 1 {
		t.Fatalf("partial batch exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if !strings.Contains(se, "c0002") || !strings.Contains(se, "c0004") {
		t.Fatalf("stderr missing refused IDs c0002/c0004:\n%s", se)
	}
	if subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "main"); subj != "tracker: approve c0001 c0003" {
		t.Fatalf("subject = %q, want %q", subj, "tracker: approve c0001 c0003")
	}
	if f.gitRaw(f.origin, "rev-parse", "main~1") != before {
		t.Fatalf("expected exactly 1 commit for valid tickets c0001 c0003")
	}
	if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/c0002/approval.md"); ok {
		t.Fatalf("refused c0002 was unexpectedly approved")
	}
	if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/c0004/approval.md"); ok {
		t.Fatalf("refused c0004 was unexpectedly approved")
	}

	// Offline / failed publish fallback writes per-ticket refs/zn/pending-approve/<id>.
	f2 := newFixture(t)
	f2.seedBacklogIssue(f2.hostA, "c0011", "ready", "Pend 1.", "")
	f2.seedBacklogIssue(f2.hostA, "c0012", "ready", "Pend 2.", "")
	f2.commitAndPush(f2.hostA, "seed pending pair")
	code, _, se = f2.runZn(f2.hostB, true, map[string]string{"PICKMAN_PUBLISH": "0"}, "approve", "c0011", "c0012")
	if code == 0 {
		t.Fatalf("expected non-zero when PICKMAN_PUBLISH=0")
	}
	if !strings.Contains(se, "./zn approve c0011 --publish") || !strings.Contains(se, "./zn approve c0012 --publish") {
		t.Fatalf("stderr missing per-ticket retry commands:\n%s", se)
	}
	if f2.refSHA(f2.hostB, "refs/zn/pending-approve/c0011") == "" || f2.refSHA(f2.hostB, "refs/zn/pending-approve/c0012") == "" {
		t.Fatalf("expected pending-approve refs for both c0011 and c0012")
	}

	// Partial batched --publish publishes pending pair in 1 commit while reporting missing c0013.
	code, so, se = f2.runZn(f2.hostB, true, nil, "approve", "c0011", "c0012", "c0013", "--publish")
	if code != 1 {
		t.Fatalf("partial --publish exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if !strings.Contains(se, "c0013") {
		t.Fatalf("stderr missing c0013 refusal:\n%s", se)
	}
	if subj := f2.gitRaw(f2.origin, "log", "-1", "--format=%s", "main"); subj != "tracker: approve c0011 c0012" {
		t.Fatalf("--publish subject = %q, want %q", subj, "tracker: approve c0011 c0012")
	}
	if f2.refSHA(f2.hostB, "refs/zn/pending-approve/c0011") != "" || f2.refSHA(f2.hostB, "refs/zn/pending-approve/c0012") != "" {
		t.Fatalf("pending-approve refs were not deleted after batched --publish")
	}
}

func TestF0709AC4_DestinationBatchingOriginLayerAndWorktree(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedActiveOriginLayer("R0001", "c0001", "c0002")
	f.seedActiveOriginLayer("R0002", "c0003", "")
	f.seedBacklogIssue(f.hostA, "c0004", "ready", "Main one.", "")
	f.seedBacklogIssue(f.hostA, "c0005", "ready", "Prep A.", "")
	f.seedBacklogIssue(f.hostA, "c0006", "ready", "Prep B.", "")
	f.commitAndPush(f.hostA, "seed backlog c0004 c0005 c0006")

	// Create one local prep worktree in hostB modifying both c0005 and c0006.
	f.gitRaw(f.hostB, "fetch", "-q", "origin", "main")
	f.gitRaw(f.hostB, "checkout", "-q", "main")
	f.gitRaw(f.hostB, "merge", "-q", "--ff-only", "origin/main")
	prepTree := filepath.Join(f.hostB, ".worktree", "prep-shared")
	f.gitRaw(f.hostB, "worktree", "add", "-q", "-b", "prep-shared", prepTree)
	d5 := issueDoc("c0005", "", "ready", "prepared-a-b-c", "Prep A v2.", "")
	d6 := issueDoc("c0006", "", "ready", "prepared-a-b-c", "Prep B v2.", "")
	f.write(prepTree, rootRel+"/issues/c0005/c0005.md", d5)
	f.write(prepTree, rootRel+"/issues/c0005/explainer.html", explainerHTML("c0005", d5, checkSh, "item.spec.luau", specFile, ""))
	f.write(prepTree, rootRel+"/issues/c0006/c0006.md", d6)
	f.write(prepTree, rootRel+"/issues/c0006/explainer.html", explainerHTML("c0006", d6, checkSh, "item.spec.luau", specFile, ""))
	f.gitRaw(prepTree, "add", "-A")
	f.gitRaw(prepTree, "commit", "-q", "-m", "update prep pair")
	f.gitRaw(prepTree, "push", "-q", "-u", "origin", "prep-shared")

	r1Before := f.refSHA(f.origin, "refs/heads/R0001/1/c0001")
	r2Before := f.refSHA(f.origin, "refs/heads/R0002/1/c0003")
	prepBefore := f.refSHA(f.origin, "refs/heads/prep-shared")
	mainBefore := f.refSHA(f.origin, "refs/heads/main")

	f.resetGitLog()
	code, so, se := f.runZn(prepTree, true, nil, "approve", "c0001", "c0002", "c0003", "c0004", "c0005", "c0006")
	if code != 0 {
		t.Fatalf("multi-destination batch exit %d\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "refs/heads/R0001/1/c0001"); subj != "tracker: approve c0001 c0002" {
		t.Fatalf("R0001 subject = %q, want %q", subj, "tracker: approve c0001 c0002")
	}
	if f.gitRaw(f.origin, "rev-parse", "refs/heads/R0001/1/c0001~1") != r1Before {
		t.Fatalf("expected exactly 1 commit on R0001/1/c0001")
	}
	if subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "refs/heads/R0002/1/c0003"); subj != "tracker: approve c0003" {
		t.Fatalf("R0002 subject = %q, want %q", subj, "tracker: approve c0003")
	}
	if f.gitRaw(f.origin, "rev-parse", "refs/heads/R0002/1/c0003~1") != r2Before {
		t.Fatalf("expected exactly 1 commit on R0002/1/c0003")
	}
	if subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "refs/heads/prep-shared"); subj != "tracker: approve c0005 c0006" {
		t.Fatalf("prep-shared subject = %q, want %q", subj, "tracker: approve c0005 c0006")
	}
	if f.gitRaw(f.origin, "rev-parse", "refs/heads/prep-shared~1") != prepBefore {
		t.Fatalf("expected exactly 1 commit on prep-shared")
	}
	if subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "refs/heads/main"); subj != "tracker: approve c0004" {
		t.Fatalf("main subject = %q, want %q", subj, "tracker: approve c0004")
	}
	if f.gitRaw(f.origin, "rev-parse", "refs/heads/main~1") != mainBefore {
		t.Fatalf("expected exactly 1 commit on main")
	}
	if pushes := f.countLogPrefix("push "); pushes != 4 {
		t.Fatalf("expected 4 pushes (1 per destination), got %d:\n%v", pushes, f.gitLogLines())
	}

	// origin/<layer> refuses PICKMAN_PUBLISH=0 loudly with no pending-approve ref.
	f2 := newFixture(t)
	f2.seedActiveOriginLayer("R0001", "c0011", "c0012")
	code, _, se = f2.runZn(f2.hostB, true, map[string]string{"PICKMAN_PUBLISH": "0"}, "approve", "c0011", "c0012")
	if code == 0 {
		t.Fatalf("expected failure for origin/<layer> batch with PICKMAN_PUBLISH=0")
	}
	if f2.refSHA(f2.hostB, "refs/zn/pending-approve/c0011") != "" || f2.refSHA(f2.hostB, "refs/zn/pending-approve/c0012") != "" {
		t.Fatalf("origin/<layer> batch must not create pending-approve refs")
	}
}

func TestF0709AC5_ParallelCheckAndFlagPositions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedBacklogIssue(f.hostA, "c0001", "ready", "One.", "")
	f.seedBacklogIssue(f.hostA, "c0002", "ready", "Two.", "")
	f.seedBacklogIssue(f.hostA, "c0003", "ready", "Three.", "")
	f.commitAndPush(f.hostA, "seed check set")

	if code, _, se := f.runZn(f.hostB, true, nil, "approve", "c0001", "c0002"); code != 0 {
		t.Fatalf("setup batch approve failed (%d):\n%s", code, se)
	}
	// All approved check with flag before IDs and duplicate IDs: deterministic first-seen order.
	code, so, se := f.runZn(f.hostB, false, nil, "approve", "--check", "c0002", "c0001", "c0002")
	if code != 0 {
		t.Fatalf("--check failed (%d):\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	lines := strings.Split(strings.TrimSpace(so), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "c0002 approved ") || !strings.HasPrefix(lines[1], "c0001 approved ") {
		t.Fatalf("unexpected --check stdout lines: %q", lines)
	}

	// Partial failure in --check (flag after IDs): c0001 passes on stdout, c0003 fails on stderr.
	code, so, se = f.runZn(f.hostB, false, nil, "approve", "c0001", "c0003", "--check")
	if code != 1 {
		t.Fatalf("partial --check exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if !strings.Contains(so, "c0001 approved ") || !strings.Contains(se, "c0003 has no approval") {
		t.Fatalf("unexpected partial --check output:\nstdout:\n%s\nstderr:\n%s", so, se)
	}

	// --publish before IDs works identically.
	f.gitRaw(f.hostA, "pull", "-q", "--ff-only", "origin", "main")
	f.seedBacklogIssue(f.hostA, "c0004", "ready", "Four.", "")
	f.seedBacklogIssue(f.hostA, "c0005", "ready", "Five.", "")
	f.commitAndPush(f.hostA, "seed c0004 c0005")
	if code, _, _ := f.runZn(f.hostB, true, map[string]string{"PICKMAN_PUBLISH": "0"}, "approve", "c0004", "c0005"); code == 0 {
		t.Fatalf("expected pending failure")
	}
	code, so, se = f.runZn(f.hostB, true, nil, "approve", "--publish", "c0004", "c0005")
	if code != 0 {
		t.Fatalf("--publish before IDs failed (%d):\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "main"); subj != "tracker: approve c0004 c0005" {
		t.Fatalf("--publish subject = %q, want %q", subj, "tracker: approve c0004 c0005")
	}
}

func TestF0709AC6_SingleIDUnchanged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedBacklogIssue(f.hostA, "c0001", "ready", "One.", "")
	f.commitAndPush(f.hostA, "seed c0001")
	code, so, se := f.runZn(f.hostB, true, nil, "approve", "c0001")
	if code != 0 {
		t.Fatalf("single approve failed (%d):\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if !strings.Contains(so, "c0001: approving in origin/main") || !strings.Contains(so, "published c0001 to origin/main: it counts now") {
		t.Fatalf("single approve output changed:\n%s", so)
	}
	code, so, se = f.runZn(f.hostB, false, nil, "approve", "c0001", "--check")
	if code != 0 || !strings.HasPrefix(so, "c0001 approved ") {
		t.Fatalf("single --check changed (%d):\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
}
