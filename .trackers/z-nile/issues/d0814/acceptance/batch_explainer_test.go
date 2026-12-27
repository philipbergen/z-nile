package d0814_test

// d0814 acceptance tests (sequestered, strictly black-box over the compiled `zn` binary in throwaway git fixtures).
// Standard library only; one test per checked acceptance criterion (c0665).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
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
	buildOnce sync.Once
	builtZn   string
	buildErr  error
)

func goDirD0814(t *testing.T) string {
	t.Helper()
	if d := os.Getenv("D0814_GO_DIR"); d != "" {
		return d
	}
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

func znBin(t *testing.T) string {
	t.Helper()
	if override := os.Getenv("D0814_TEST_ZN_BIN"); override != "" {
		return override
	}
	goDir := goDirD0814(t)
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "d0814-bin-*")
		if err != nil {
			buildErr = err
			return
		}
		out := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, "./cmd/zn")
		cmd.Dir = goDir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if b, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %w\n%s", err, b)
			return
		}
		builtZn = out
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtZn
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func normalizeContract(s string) string {
	n := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if n != "" && !strings.HasSuffix(n, "\n") {
		n += "\n"
	}
	return n
}

func canonCheckSh(s string) string {
	n := normalizeContract(s)
	n = strings.ReplaceAll(n, "/issues/active/", "/issues/")
	n = strings.ReplaceAll(n, "/issues/done/", "/issues/")
	n = strings.ReplaceAll(n, "/rafts/active/", "/rafts/")
	n = strings.ReplaceAll(n, "/rafts/done/", "/rafts/")
	return n
}

func sectionBody(text, heading string) string {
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
	var acc []string
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		acc = append(acc, lines[i])
	}
	return strings.Join(acc, "\n")
}

var (
	contractDeclRe = regexp.MustCompile(`(?m)\bcontractHeads\s*=\s*\[\]string\{([^}]*)\}`)
	contractHeadRe = regexp.MustCompile(`"([^"]+)"`)
)

func contractHeads(t *testing.T) []string {
	t.Helper()
	p := filepath.Join(goDirD0814(t), "internal", "trackerfmt", "contract.go")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	m := contractDeclRe.FindStringSubmatch(string(raw))
	if m == nil {
		t.Fatalf("contractHeads missing in %s", p)
	}
	matches := contractHeadRe.FindAllStringSubmatch(m[1], -1)
	heads := make([]string, 0, len(matches))
	for _, hm := range matches {
		heads = append(heads, hm[1])
	}
	return heads
}

func contractHash(t *testing.T, doc, checkText, specName, specText, guessesText string) string {
	t.Helper()
	normDoc := normalizeContract(doc)
	heads := contractHeads(t)
	secParts := make([]string, 0, len(heads))
	for _, h := range heads {
		secParts = append(secParts, "## "+h+"\n"+sectionBody(normDoc, h))
	}
	design := normalizeContract(strings.Join(secParts, "\n"))
	ck := canonCheckSh(checkText)
	chunks := []string{
		fmt.Sprintf("design\n%d\n%s", len(design), design),
		fmt.Sprintf("check.sh\n%d\n%s", len(ck), ck),
	}
	if g := normalizeContract(guessesText); g != "" {
		chunks = append(chunks, fmt.Sprintf("guesses\n%d\n%s", len(g), g))
	}
	if specName != "" {
		v := normalizeContract(specText)
		chunks = append(chunks, fmt.Sprintf("%s\n%d\n%s", specName, len(v), v))
	}
	return sha256Hex(strings.Join(chunks, "\n"))
}

func explainerHTML(t *testing.T, id, doc, checkText, specName, specText, guessesText string) string {
	t.Helper()
	hash := contractHash(t, doc, checkText, specName, specText, guessesText)
	return fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="%s"><title>%s</title></head><body>
<section id="idea"><p>Test fixture approval page for %s.</p></section>
<section id="before"><svg viewBox="0 0 10 10"><rect width="4" height="4"/></svg></section>
<section id="changes"><p>No touched modules listed in fixture doc.</p></section>
<section id="after"><svg viewBox="0 0 10 10"><circle r="3"/></svg></section>
<section id="choices"><div class="choice"><ul class="pros"><li>simple</li></ul><ul class="cons"><li>fixture only</li></ul></div></section>
</body></html>
`, hash, id, id)
}

func issueDoc(id, raft, risk, approval, trib, solution string, size int) string {
	sizeLine := ""
	if size > 0 {
		sizeLine = fmt.Sprintf("size: %d\n", size)
	}
	return fmt.Sprintf(`---
id: %s
type: chore
title: Item %s
slug: item-%s
raft: %s
depends_on: []
tributary: %s
risk: %s
approval: %s
%semergent: false
design: ready
created: 2026-12-27
idea: challenged
status: prepared-quiet-silver-lark
---

# %s: Item %s

## Problem
Need batch approval explainer check for %s.

## Solution
%s

## Design
Keep contract stable for %s.

## Acceptance criteria
- AC1: holds.

## Test plan
item.spec.luau :: holds -> AC1

## Open to the human
none
`, id, id, id, raft, trib, risk, approval, sizeLine, id, id, id, solution, id)
}

func raftDoc(raft, issues string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: Raft %s
slug: raft-%s
single: true
issues: [%s]
design: ready
created: 2026-12-27
status: active-a-b-c
---

# %s: Raft %s

## Theme
Hold contract.
`, raft, raft, raft, issues, raft, raft)
}

func seedProvenance(id string) string {
	return fmt.Sprintf("# Provenance: %s\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-27 00:00 | confirmed | human:%s | - |\n", id, ownerName)
}

func preApproval(when, who, doc, checkText, specName, specText string) string {
	parts := [][2]string{
		{"design", doc},
		{"check.sh", checkText},
		{"spec:" + specName, specText},
	}
	var partCells, hashChunks []string
	for _, p := range parts {
		h := sha256Hex(p[1])
		partCells = append(partCells, p[0]+"="+h)
		hashChunks = append(hashChunks, p[0]+"="+h)
	}
	hash := sha256Hex(strings.Join(hashChunks, "\n"))
	return fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n%s\t%s\t%s\t%s\n", when, who, hash, strings.Join(partCells, ";"))
}

func cleanPath() string {
	var out []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		sl := filepath.ToSlash(filepath.Clean(dir))
		if strings.HasSuffix(sl, "/z-nile/bin") || sl == "z-nile/bin" {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func realGitPath() string {
	if p := os.Getenv("ZN_REAL_GIT"); p != "" {
		return p
	}
	for _, dir := range filepath.SplitList(cleanPath()) {
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

type fixture struct {
	t       *testing.T
	base    string
	origin  string
	hostA   string
	hostB   string
	shimDir string
	openLog string
	gitLog  string
	home    string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		t:       t,
		base:    base,
		origin:  filepath.Join(base, "origin.git"),
		hostA:   filepath.Join(base, "hostA"),
		hostB:   filepath.Join(base, "hostB"),
		shimDir: filepath.Join(base, "shim"),
		openLog: filepath.Join(base, "open.log"),
		gitLog:  filepath.Join(base, "git.log"),
		home:    filepath.Join(base, "home"),
	}
	for _, d := range []string{f.shimDir, f.home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.writeGitShim()
	f.writeOpenerShim(fmt.Sprintf("printf '%%s\\n' \"$1\" >> %q\necho \"OPENED:$1\"\nexit 0\n", f.openLog))
	f.gitRaw(base, "init", "--bare", "-q", "-b", "main", f.origin)
	f.gitRaw(base, "clone", "-q", f.origin, f.hostA)
	f.gitRaw(f.hostA, "config", "user.name", hostAName)
	f.gitRaw(f.hostA, "config", "user.email", hostAEmail)
	f.write(f.hostA, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write(f.hostA, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	f.write(f.hostA, "z-nile/lib/fence.sh", fenceStub)
	f.write(f.hostA, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"pipeline\"\npurpose = \"Pipeline.\"\n")
	f.write(f.hostA, ".trackers/next", "issue 100 alpha-bravo\nraft 100 alpha-bravo\n")
	f.gitRaw(f.hostA, "add", "-A")
	f.gitRaw(f.hostA, "commit", "-q", "-m", "seed repo")
	f.gitRaw(f.hostA, "push", "-q", "-u", "origin", "main")
	f.gitRaw(base, "clone", "-q", f.origin, f.hostB)
	f.gitRaw(f.hostB, "config", "user.name", ownerName)
	f.gitRaw(f.hostB, "config", "user.email", ownerEmail)
	return f
}

func (f *fixture) writeGitShim() {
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
`, f.gitLog, realGitPath())
	if err := os.WriteFile(filepath.Join(f.shimDir, "git"), []byte(shim), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) writeOpenerShim(body string) {
	f.t.Helper()
	for _, name := range []string{"open", "xdg-open"} {
		p := filepath.Join(f.shimDir, name)
		if err := os.WriteFile(p, []byte("#!/usr/bin/env bash\n"+body+"\n"), 0o755); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *fixture) resetLogs() {
	f.t.Helper()
	_ = os.Remove(f.openLog)
	_ = os.Remove(f.gitLog)
}

func (f *fixture) linesOf(p string) []string {
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (f *fixture) openCalls() []string { return f.linesOf(f.openLog) }

func (f *fixture) countGitPrefix(prefix string) int {
	n := 0
	for _, l := range f.linesOf(f.gitLog) {
		if strings.HasPrefix(l, prefix) {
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

func (f *fixture) cleanEnv(extra map[string]string) []string {
	env := []string{
		"PATH=" + f.shimDir + string(os.PathListSeparator) + cleanPath(),
		"HOME=" + f.home,
		"TMPDIR=" + f.base,
		"LANG=C",
		"LC_ALL=C",
		"TERM=dumb",
		"GIT_TERMINAL_PROMPT=0",
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"D0814_OPEN_LOG=" + f.openLog,
	}
	for k, v := range extra {
		env = append(env, k+"="+v)
	}
	return env
}

func (f *fixture) gitRaw(dir string, args ...string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, realGitPath(), args...)
	cmd.Dir = dir
	cmd.Env = f.cleanEnv(nil)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) gitShow(dir, rev, rel string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, realGitPath(), "show", rev+":"+rel)
	cmd.Dir = dir
	cmd.Env = f.cleanEnv(nil)
	out, err := cmd.Output()
	return string(out), err == nil
}

func (f *fixture) refSHA(dir, ref string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, realGitPath(), "rev-parse", "-q", "--verify", ref)
	cmd.Dir = dir
	cmd.Env = f.cleanEnv(nil)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) seedBacklogIssue(dir, id, solution string, withExplainer bool, explainerOverride string) string {
	f.t.Helper()
	d := rootRel + "/issues/" + id
	doc := issueDoc(id, "", "normal", "pre-code", "pipeline", solution, 20)
	f.write(dir, d+"/"+id+".md", doc)
	f.write(dir, d+"/check.sh", checkSh)
	f.write(dir, d+"/acceptance/item.spec.luau", specFile)
	f.write(dir, d+"/provenance.md", seedProvenance(id))
	if withExplainer {
		page := explainerOverride
		if page == "" {
			page = explainerHTML(f.t, id, doc, checkSh, "item.spec.luau", specFile, "")
		}
		f.write(dir, d+"/explainer.html", page)
	}
	return doc
}

func (f *fixture) seedActiveOriginLayer(raft, id string) {
	f.t.Helper()
	doc := issueDoc(id, raft, "normal", "pre-code", "pipeline", "Base "+id+".", 20)
	f.write(f.hostA, rootRel+"/rafts/active/"+raft+"/"+raft+".md", raftDoc(raft, id))
	f.write(f.hostA, rootRel+"/rafts/active/"+raft+"/check.sh", checkSh)
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/"+id+".md", doc)
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/check.sh", checkSh)
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/acceptance/item.spec.luau", specFile)
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/explainer.html", explainerHTML(f.t, id, doc, checkSh, "item.spec.luau", specFile, ""))
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/approval.md", preApproval("2026-12-27T00:00:00Z", ownerName, doc, checkSh, "item.spec.luau", specFile))
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/provenance.md", seedProvenance(id))
	f.commitAndPush(f.hostA, "tracker: ready "+raft+" "+id)

	f.gitRaw(f.hostA, "checkout", "-q", "-b", raft+"/1/"+id)
	f.write(f.hostA, "z-nile/"+raft+".txt", "done\n")
	f.gitRaw(f.hostA, "add", "z-nile/"+raft+".txt")
	f.gitRaw(f.hostA, "commit", "-q", "-m", id+": build "+id)
	gText := "# guesses\n- G1 (build, 2026-12-27): opt. Chose: a. Why: clear.\n"
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/guesses.md", gText)
	f.write(f.hostA, rootRel+"/issues/active/"+id+"/explainer.html", explainerHTML(f.t, id, doc, checkSh, "item.spec.luau", specFile, gText))
	f.gitRaw(f.hostA, "add", "-A")
	f.gitRaw(f.hostA, "commit", "-q", "-m", "post-finish updates for "+raft)
	f.gitRaw(f.hostA, "push", "-q", "-u", "origin", raft+"/1/"+id)
	f.gitRaw(f.hostA, "checkout", "-q", "main")
}

func (f *fixture) commitAndPush(dir, msg string) {
	f.t.Helper()
	f.gitRaw(dir, "add", "-A")
	f.gitRaw(dir, "commit", "-q", "-m", msg)
	f.gitRaw(dir, "push", "-q", "origin", "HEAD")
}

// runZnPTY runs zn under a PTY and answers each `? [y/N]` prompt using the provided answers slice
// (when eof is true it sends EOF on stdin/pty instead of answering).
func (f *fixture) runZnPTY(dir string, extra map[string]string, answers []string, sendEOF bool, args ...string) (int, string, string) {
	f.t.Helper()
	merged := map[string]string{"ZN_LAUNCHER_TOP": dir, "ZN_TOP": dir, "ZN_CWD": ""}
	for k, v := range extra {
		merged[k] = v
	}
	env := f.cleanEnv(merged)
	outFile := filepath.Join(f.base, "pty-out")
	errFile := filepath.Join(f.base, "pty-err")
	_ = os.Remove(outFile)
	_ = os.Remove(errFile)
	ansJSON, _ := json.Marshal(answers)
	eofFlag := "0"
	if sendEOF {
		eofFlag = "1"
	}
	py := `import errno, fcntl, json, os, pty, select, subprocess, sys, termios
out_path, err_path, ans_json, eof_flag = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
argv = sys.argv[5:]
answers = json.loads(ans_json)
ans_idx = 0
send_eof = (eof_flag == "1")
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
                tail = (tail + data)[-256:]
                while b"? [y/N]" in tail:
                    idx = tail.find(b"? [y/N]")
                    tail = tail[idx + len(b"? [y/N]"):]
                    if send_eof:
                        os.write(master, b"\x04")
                    elif ans_idx < len(answers):
                        os.write(master, (answers[ans_idx] + "\n").encode())
                        ans_idx += 1
                    else:
                        os.write(master, b"y\n")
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
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pyArgs := append([]string{"-c", py, outFile, errFile, string(ansJSON), eofFlag, znBin(f.t)}, args...)
	cmd := exec.CommandContext(ctx, "python3", pyArgs...)
	cmd.Dir = dir
	cmd.Env = env
	code := 0
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("pty exec zn %v: %v", args, err)
		}
	}
	so, _ := os.ReadFile(outFile)
	se, _ := os.ReadFile(errFile)
	return code, string(so), string(se)
}

func (f *fixture) runZn(dir string, extra map[string]string, args ...string) (int, string, string) {
	f.t.Helper()
	merged := map[string]string{"ZN_LAUNCHER_TOP": dir, "ZN_TOP": dir, "ZN_CWD": ""}
	for k, v := range extra {
		merged[k] = v
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, znBin(f.t), args...)
	cmd.Dir = dir
	cmd.Env = f.cleanEnv(merged)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	code := 0
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("exec zn %v: %v", args, err)
		}
	}
	return code, outBuf.String(), errBuf.String()
}

func assertOrdered(t *testing.T, haystack string, needles ...string) {
	t.Helper()
	prev := -1
	for _, n := range needles {
		idx := strings.Index(haystack[prev+1:], n)
		if idx < 0 {
			t.Fatalf("missing or out-of-order %q after offset %d in output:\n%s", n, prev, haystack)
		}
		prev = prev + 1 + idx
	}
}

func TestD0814AC1_BatchOpensAndPromptsInOrder(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("PTY test requires darwin or linux")
	}
	f := newFixture(t)
	f.seedBacklogIssue(f.hostA, "c0001", "One.", true, "")
	f.seedBacklogIssue(f.hostA, "c0002", "Two.", true, "")
	f.seedBacklogIssue(f.hostA, "c0003", "Three.", true, "")
	f.commitAndPush(f.hostA, "seed c0001 c0002 c0003")

	f.resetLogs()
	code, so, se := f.runZnPTY(f.hostB, nil, []string{"y", "y"}, false, "approve", "c0002", "c0001")
	if code != 0 {
		t.Fatalf("batch approve exit %d\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	opens := f.openCalls()
	if len(opens) != 2 || !strings.Contains(opens[0], "c0002") || !strings.Contains(opens[1], "c0001") {
		t.Fatalf("expected 2 opens in order [c0002, c0001], got %v\nstdout:\n%s\nstderr:\n%s", opens, so, se)
	}
	assertOrdered(t, so, "OPENED:", "Approve c0002, contract ", "? [y/N]", "OPENED:", "Approve c0001, contract ", "? [y/N]")
	if subj := f.gitRaw(f.origin, "log", "-1", "--format=%s", "main"); subj != "tracker: approve c0002 c0001" {
		t.Fatalf("batch subject = %q, want tracker: approve c0002 c0001", subj)
	}

	// Single-ID approve remains unchanged.
	f.resetLogs()
	code, so, se = f.runZnPTY(f.hostB, nil, []string{"y"}, false, "approve", "c0003")
	if code != 0 {
		t.Fatalf("single approve exit %d\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if len(f.openCalls()) != 1 || !strings.Contains(f.openCalls()[0], "c0003") {
		t.Fatalf("expected single open for c0003, got %v", f.openCalls())
	}
	assertOrdered(t, so, "OPENED:", "Approve c0003, contract ", "? [y/N]")

	// No --one-by-one flag added.
	if code, _, se := f.runZn(f.hostB, nil, "approve", "c0001", "c0002", "--one-by-one"); code == 0 || !strings.Contains(se, "unknown option") {
		t.Fatalf("unexpected --one-by-one acceptance: code=%d stderr=%q", code, se)
	}
}

func TestD0814AC2_BatchExplainerGatesAndPartialFailure(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("PTY test requires darwin or linux")
	}
	f := newFixture(t)
	// c0001 missing page, c0002 invalid zn-fill page, c0004 answer n, c0006 answer ye, c0008 answer y.
	f.seedBacklogIssue(f.hostA, "c0001", "Missing page.", false, "")
	d2 := f.seedBacklogIssue(f.hostA, "c0002", "Invalid page.", false, "")
	badPage := strings.Replace(explainerHTML(f.t, "c0002", d2, checkSh, "item.spec.luau", specFile, ""), `id="idea"`, `id="idea" class="zn-fill"`, 1)
	f.write(f.hostA, rootRel+"/issues/c0002/explainer.html", badPage)
	f.seedBacklogIssue(f.hostA, "c0004", "Decline n.", true, "")
	f.seedBacklogIssue(f.hostA, "c0005", "Decline EOF.", true, "")
	f.seedBacklogIssue(f.hostA, "c0006", "Decline ye.", true, "")
	f.seedBacklogIssue(f.hostA, "c0007", "Opener fails.", true, "")
	f.seedBacklogIssue(f.hostA, "c0008", "Accept y.", true, "")
	f.seedBacklogIssue(f.hostA, "c0009", "Clean worktree.", true, "")
	f.seedBacklogIssue(f.hostA, "c0003", "Dirty worktree.", true, "")
	f.commitAndPush(f.hostA, "seed gate batch")

	// Part A: missing/invalid refuse before open; n and ye refuse per ticket; y still approves.
	f.resetLogs()
	code, so, se := f.runZnPTY(f.hostB, nil, []string{"n", "ye", "y"}, false, "approve", "c0001", "c0002", "c0004", "c0006", "c0008")
	if code != 1 {
		t.Fatalf("partial gate batch exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	opens := strings.Join(f.openCalls(), "\n")
	if strings.Contains(opens, "c0001") || strings.Contains(opens, "c0002") {
		t.Fatalf("missing/invalid pages must not open:\n%s", opens)
	}
	if strings.Contains(so, "Approve c0001,") || strings.Contains(so, "Approve c0002,") {
		t.Fatalf("missing/invalid pages must not prompt:\n%s", so)
	}
	if !strings.Contains(opens, "c0004") || !strings.Contains(opens, "c0006") || !strings.Contains(opens, "c0008") {
		t.Fatalf("valid pages c0004/c0006/c0008 must open:\n%s", opens)
	}
	for _, needle := range []string{"the explainer page does not hold", "not approved (n)", "not approved (ye)"} {
		if !strings.Contains(se, needle) {
			t.Errorf("stderr missing %q:\n%s", needle, se)
		}
	}
	if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/c0008/approval.md"); !ok {
		t.Fatalf("confirmed c0008 must be approved")
	}
	for _, unapproved := range []string{"c0001", "c0002", "c0004", "c0006"} {
		if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/"+unapproved+"/approval.md"); ok {
			t.Fatalf("refused %s must not be approved", unapproved)
		}
	}

	// Part B: EOF refuses without recording (use two distinct IDs to stay on batch path).
	f.resetLogs()
	code, so, se = f.runZnPTY(f.hostB, nil, nil, true, "approve", "c0005", "c0007")
	if code != 1 || !strings.Contains(se, "not approved (no answer)") {
		t.Fatalf("EOF batch: code=%d stdout=%q stderr=%q", code, so, se)
	}
	if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/c0005/approval.md"); ok {
		t.Fatalf("EOF ticket c0005 must not be approved")
	}
	if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/c0007/approval.md"); ok {
		t.Fatalf("EOF ticket c0007 must not be approved")
	}

	// Part C: opener failure warns before prompt and still approves on y.
	f.resetLogs()
	f.writeOpenerShim(fmt.Sprintf("printf '%%s\\n' \"$1\" >> %q\nexit 1\n", f.openLog))
	code, so, se = f.runZnPTY(f.hostB, nil, []string{"y", "y"}, false, "approve", "c0007", "c0005")
	if code != 0 {
		t.Fatalf("opener-failure batch exit %d\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if !strings.Contains(se, "warning: could not open ") {
		t.Fatalf("missing opener warning in stderr:\n%s", se)
	}
	if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/c0007/approval.md"); !ok {
		t.Fatalf("c0007 should be approved on y despite opener failure")
	}
	if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/c0005/approval.md"); !ok {
		t.Fatalf("c0005 should be approved on y despite opener failure")
	}

	// Part D: dirty/uncommitted explainer in local worktree refuses before open while clean sibling approves.
	f.writeOpenerShim(fmt.Sprintf("printf '%%s\\n' \"$1\" >> %q\necho \"OPENED:$1\"\nexit 0\n", f.openLog))
	f.gitRaw(f.hostB, "fetch", "-q", "origin", "main")
	f.gitRaw(f.hostB, "checkout", "-q", "main")
	f.gitRaw(f.hostB, "merge", "-q", "--ff-only", "origin/main")
	wt := filepath.Join(f.hostB, ".worktree", "prep-dirty")
	f.gitRaw(f.hostB, "worktree", "add", "-q", "-b", "prep-dirty", wt)
	d3 := issueDoc("c0003", "", "normal", "pre-code", "pipeline", "Dirty v2.", 20)
	d9 := issueDoc("c0009", "", "normal", "pre-code", "pipeline", "Clean v2.", 20)
	f.write(wt, rootRel+"/issues/c0003/c0003.md", d3)
	f.write(wt, rootRel+"/issues/c0003/explainer.html", explainerHTML(f.t, "c0003", d3, checkSh, "item.spec.luau", specFile, ""))
	f.write(wt, rootRel+"/issues/c0009/c0009.md", d9)
	f.write(wt, rootRel+"/issues/c0009/explainer.html", explainerHTML(f.t, "c0009", d9, checkSh, "item.spec.luau", specFile, ""))
	f.gitRaw(wt, "add", "-A")
	f.gitRaw(wt, "commit", "-q", "-m", "prep dirty pair")
	f.gitRaw(wt, "push", "-q", "-u", "origin", "prep-dirty")
	// Leave uncommitted edit on c0003 explainer.html.
	f.write(wt, rootRel+"/issues/c0003/explainer.html", explainerHTML(f.t, "c0003", d3, checkSh, "item.spec.luau", specFile, "")+"\n<!-- dirty -->\n")
	f.resetLogs()
	code, so, se = f.runZnPTY(wt, nil, []string{"y"}, false, "approve", "c0003", "c0009")
	if code != 1 {
		t.Fatalf("dirty explainer batch exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if strings.Contains(strings.Join(f.openCalls(), "\n"), "c0003") {
		t.Fatalf("dirty c0003 explainer must not open:\n%v", f.openCalls())
	}
	if !strings.Contains(se, "commit") || !strings.Contains(se, "c0003") {
		t.Fatalf("stderr should tell user to commit c0003 explainer:\n%s", se)
	}
	if _, ok := f.gitShow(f.origin, "refs/heads/prep-dirty", rootRel+"/issues/c0009/approval.md"); !ok {
		t.Fatalf("clean sibling c0009 should be approved on prep-dirty")
	}
	if _, ok := f.gitShow(f.origin, "refs/heads/prep-dirty", rootRel+"/issues/c0003/approval.md"); ok {
		t.Fatalf("dirty c0003 must not be approved")
	}
}

func TestD0814AC3_BatchTOCTOURefusesDriftedContract(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("PTY test requires darwin or linux")
	}
	f := newFixture(t)
	f.seedBacklogIssue(f.hostA, "c0001", "Original 1.", true, "")
	f.seedBacklogIssue(f.hostA, "c0002", "Original 2.", true, "")
	f.commitAndPush(f.hostA, "seed toctou main")

	// Part A: origin/main drift while c0001's explainer is open.
	mutScript := filepath.Join(f.base, "mut-main.sh")
	mutBody := fmt.Sprintf(`#!/usr/bin/env bash
printf '%%s\n' "$1" >> %q
echo "OPENED:$1"
if [[ "$1" == *c0001* && ! -f %q ]]; then
  touch %q
  printf '\n<!-- drifted -->\n' >> %q
  %q -C %q add -A
  %q -C %q commit -q -m "drift c0001"
  %q -C %q push -q origin main
fi
exit 0
`, f.openLog, filepath.Join(f.base, "mut-main.done"), filepath.Join(f.base, "mut-main.done"),
		filepath.Join(f.hostA, rootRel, "issues/c0001/c0001.md"),
		realGitPath(), f.hostA,
		realGitPath(), f.hostA,
		realGitPath(), f.hostA)
	if err := os.WriteFile(mutScript, []byte(mutBody), 0o755); err != nil {
		t.Fatal(err)
	}
	f.writeOpenerShim("exec " + mutScript + " \"$1\"")
	f.resetLogs()
	code, so, se := f.runZnPTY(f.hostB, nil, []string{"y", "y"}, false, "approve", "c0001", "c0002")
	if code != 1 {
		t.Fatalf("main TOCTOU exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if !strings.Contains(se, "the contract changed while the page was open") || !strings.Contains(se, "c0001") {
		t.Fatalf("stderr missing TOCTOU refusal for c0001:\n%s", se)
	}
	if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/c0001/approval.md"); ok {
		t.Fatalf("drifted c0001 must not be approved on origin/main")
	}
	if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/c0002/approval.md"); !ok {
		t.Fatalf("unaffected sibling c0002 must still be approved on origin/main")
	}

	// Part B: local worktree drift while c0003's explainer is open.
	f.gitRaw(f.hostB, "fetch", "-q", "origin", "main")
	f.gitRaw(f.hostB, "checkout", "-q", "main")
	f.gitRaw(f.hostB, "merge", "-q", "--ff-only", "origin/main")
	wt := filepath.Join(f.hostB, ".worktree", "prep-toctou")
	f.gitRaw(f.hostB, "worktree", "add", "-q", "-b", "prep-toctou", wt)
	d3 := issueDoc("c0003", "", "normal", "pre-code", "pipeline", "WT 3.", 20)
	d4 := issueDoc("c0004", "", "normal", "pre-code", "pipeline", "WT 4.", 20)
	f.write(wt, rootRel+"/issues/c0003/c0003.md", d3)
	f.write(wt, rootRel+"/issues/c0003/check.sh", checkSh)
	f.write(wt, rootRel+"/issues/c0003/acceptance/item.spec.luau", specFile)
	f.write(wt, rootRel+"/issues/c0003/explainer.html", explainerHTML(f.t, "c0003", d3, checkSh, "item.spec.luau", specFile, ""))
	f.write(wt, rootRel+"/issues/c0004/c0004.md", d4)
	f.write(wt, rootRel+"/issues/c0004/check.sh", checkSh)
	f.write(wt, rootRel+"/issues/c0004/acceptance/item.spec.luau", specFile)
	f.write(wt, rootRel+"/issues/c0004/explainer.html", explainerHTML(f.t, "c0004", d4, checkSh, "item.spec.luau", specFile, ""))
	f.gitRaw(wt, "add", "-A")
	f.gitRaw(wt, "commit", "-q", "-m", "prep toctou pair")
	f.gitRaw(wt, "push", "-q", "-u", "origin", "prep-toctou")

	wtMut := fmt.Sprintf(`printf '%%s\n' "$1" >> %q
echo "OPENED:$1"
if [[ "$1" == *c0003* ]]; then
  printf '\n<!-- wt drifted -->\n' >> %q
fi
exit 0
`, f.openLog, filepath.Join(wt, rootRel, "issues/c0003/c0003.md"))
	f.writeOpenerShim(wtMut)
	f.resetLogs()
	code, so, se = f.runZnPTY(wt, nil, []string{"y", "y"}, false, "approve", "c0003", "c0004")
	if code != 1 {
		t.Fatalf("worktree TOCTOU exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if !strings.Contains(se, "the contract changed while the page was open") || !strings.Contains(se, "c0003") {
		t.Fatalf("stderr missing worktree TOCTOU refusal for c0003:\n%s", se)
	}
	if _, ok := f.gitShow(f.origin, "refs/heads/prep-toctou", rootRel+"/issues/c0003/approval.md"); ok {
		t.Fatalf("drifted c0003 must not be approved on prep-toctou")
	}
	if _, ok := f.gitShow(f.origin, "refs/heads/prep-toctou", rootRel+"/issues/c0004/approval.md"); !ok {
		t.Fatalf("unaffected sibling c0004 must still be approved on prep-toctou")
	}
}

func TestD0814AC4_BatchDestinationsAndPreconfirmedFlows(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("PTY test requires darwin or linux")
	}
	f := newFixture(t)
	f.seedActiveOriginLayer("R0001", "c0001")
	f.seedBacklogIssue(f.hostA, "c0002", "Main two.", true, "")
	f.seedBacklogIssue(f.hostA, "c0003", "Prep three.", true, "")
	f.seedBacklogIssue(f.hostA, "c0004", "Prep four.", true, "")
	f.commitAndPush(f.hostA, "seed mixed destinations")

	f.gitRaw(f.hostB, "fetch", "-q", "origin", "main")
	f.gitRaw(f.hostB, "checkout", "-q", "main")
	f.gitRaw(f.hostB, "merge", "-q", "--ff-only", "origin/main")
	wt := filepath.Join(f.hostB, ".worktree", "prep-mixed")
	f.gitRaw(f.hostB, "worktree", "add", "-q", "-b", "prep-mixed", wt)
	d3 := issueDoc("c0003", "", "normal", "pre-code", "pipeline", "Prep three v2.", 20)
	d4 := issueDoc("c0004", "", "normal", "pre-code", "pipeline", "Prep four v2.", 20)
	f.write(wt, rootRel+"/issues/c0003/c0003.md", d3)
	f.write(wt, rootRel+"/issues/c0003/explainer.html", explainerHTML(f.t, "c0003", d3, checkSh, "item.spec.luau", specFile, ""))
	f.write(wt, rootRel+"/issues/c0004/c0004.md", d4)
	f.write(wt, rootRel+"/issues/c0004/explainer.html", explainerHTML(f.t, "c0004", d4, checkSh, "item.spec.luau", specFile, ""))
	f.gitRaw(wt, "add", "-A")
	f.gitRaw(wt, "commit", "-q", "-m", "update prep mixed")
	f.gitRaw(wt, "push", "-q", "-u", "origin", "prep-mixed")

	// Part A: mixed destinations prompt in input order and push once per destination.
	f.resetLogs()
	code, so, se := f.runZnPTY(wt, nil, []string{"y", "y", "y", "y"}, false, "approve", "c0001", "c0002", "c0003", "c0004")
	if code != 0 {
		t.Fatalf("mixed destinations exit %d\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	assertOrdered(t, so, "Approve c0001, contract ", "Approve c0002, contract ", "Approve c0003, contract ", "Approve c0004, contract ")
	if pushes := f.countGitPrefix("push "); pushes != 3 {
		t.Fatalf("expected 3 pushes (1 per destination), got %d:\n%v", pushes, f.linesOf(f.gitLog))
	}

	// Part B: --publish emits zero opener calls and zero [y/N] prompts.
	f.gitRaw(f.hostA, "pull", "-q", "--ff-only", "origin", "main")
	f.seedBacklogIssue(f.hostA, "c0005", "Pending five.", true, "")
	f.seedBacklogIssue(f.hostA, "c0006", "Pending six.", true, "")
	f.commitAndPush(f.hostA, "seed pending pair")
	if code, _, _ := f.runZnPTY(f.hostB, map[string]string{"PICKMAN_PUBLISH": "0"}, []string{"y", "y"}, false, "approve", "c0005", "c0006"); code == 0 {
		t.Fatalf("expected pending refusal when PICKMAN_PUBLISH=0")
	}
	f.resetLogs()
	code, so, se = f.runZnPTY(f.hostB, nil, nil, false, "approve", "c0005", "c0006", "--publish")
	if code != 0 {
		t.Fatalf("--publish exit %d\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if len(f.openCalls()) != 0 || strings.Contains(so, "? [y/N]") {
		t.Fatalf("--publish must not open or prompt: opens=%v stdout=%q", f.openCalls(), so)
	}

	// Part C: pre-confirmed digest --apply works with single y\n, zero explainer.html, and zero opener calls.
	f.gitRaw(f.hostA, "pull", "-q", "--ff-only", "origin", "main")
	f.write(f.hostA, rootRel+"/approval-rules.toml", "version = 1\n\n[[rule]]\nid = \"chore-easy\"\nstatus = \"approved\"\ntype = [\"chore\"]\nrisk = [\"easy\"]\napproved_by = \"human:Test Owner\"\napproved_at = \"2026-12-27T00:00:00Z\"\n")
	for _, id := range []string{"c0011", "c0012"} {
		d := rootRel + "/issues/" + id
		f.write(f.hostA, d+"/"+id+".md", issueDoc(id, "", "easy", "pre-code", "pipeline", "Digest "+id+".", 10))
		f.write(f.hostA, d+"/check.sh", checkSh)
	}
	f.commitAndPush(f.hostA, "seed digest rules and easy chores")
	f.gitRaw(f.hostB, "fetch", "-q", "origin", "main")
	f.gitRaw(f.hostB, "checkout", "-q", "main")
	f.gitRaw(f.hostB, "merge", "-q", "--ff-only", "origin/main")
	code, so, se = f.runZn(f.hostB, nil, "approve", "--queue")
	if code != 0 {
		t.Fatalf("approve --queue failed (%d): %s", code, se)
	}
	runRe := regexp.MustCompile(`approval run ([^:\s]+):`)
	m := runRe.FindStringSubmatch(so)
	if m == nil {
		t.Fatalf("missing run id in queue output:\n%s", so)
	}
	runID := m[1]
	if code, _, se = f.runZn(f.hostB, nil, "approve", "--ruling", runID, "digest", "approve"); code != 0 {
		t.Fatalf("--ruling digest failed (%d): %s", code, se)
	}
	f.resetLogs()
	code, so, se = f.runZnPTY(f.hostB, nil, []string{"y"}, false, "approve", "--apply", runID)
	if code != 0 {
		t.Fatalf("digest --apply failed (%d)\nstdout:\n%s\nstderr:\n%s", code, so, se)
	}
	if len(f.openCalls()) != 0 || strings.Count(so, "? [y/N]") != 1 {
		t.Fatalf("digest --apply should emit 0 opens and 1 prompt, got opens=%v prompts=%d\nstdout:\n%s", f.openCalls(), strings.Count(so, "? [y/N]"), so)
	}
	for _, id := range []string{"c0011", "c0012"} {
		if _, ok := f.gitShow(f.origin, "main", rootRel+"/issues/"+id+"/approval.md"); !ok {
			t.Fatalf("digest --apply did not record approval.md for %s", id)
		}
	}
}
