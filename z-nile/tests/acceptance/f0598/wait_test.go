package f0598_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	rootRel = ".trackers/z-nile"
	checkSh = "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
)

var znBinary string

func TestMain(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	tmp, err := os.MkdirTemp("", "f0598-zn-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "f0598: mktemp: %v\n", err)
		return 2
	}
	defer os.RemoveAll(tmp)
	goDir := os.Getenv("F0598_GO_DIR")
	if goDir == "" {
		if wd, err := os.Getwd(); err == nil {
			for dir := wd; ; dir = filepath.Dir(dir) {
				if _, serr := os.Stat(filepath.Join(dir, "go.mod")); serr == nil {
					goDir = dir
					break
				}
				if _, serr := os.Stat(filepath.Join(dir, "z-nile", "go", "go.mod")); serr == nil {
					goDir = filepath.Join(dir, "z-nile", "go")
					break
				}
				if filepath.Dir(dir) == dir {
					break
				}
			}
		}
	}
	if goDir == "" {
		fmt.Fprintln(os.Stderr, "f0598: cannot locate z-nile/go")
		return 2
	}
	bin := filepath.Join(tmp, "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, berr := cmd.CombinedOutput(); berr != nil {
		fmt.Fprintf(os.Stderr, "f0598: go build ./cmd/zn: %v\n%s\n", berr, out)
		return 2
	}
	znBinary = bin
	return m.Run()
}

func goDir(t *testing.T) string {
	t.Helper()
	if d := os.Getenv("F0598_GO_DIR"); d != "" {
		return d
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "go", "go.mod")); err == nil {
			return filepath.Join(dir, "z-nile", "go")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("cannot locate z-nile/go from %s", dir)
		}
		dir = parent
	}
}

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("F0598_TOP"); top != "" {
		return top
	}
	return filepath.Dir(filepath.Dir(goDir(t)))
}

func buildZN(t *testing.T) string {
	t.Helper()
	if znBinary == "" {
		t.Fatal("znBinary not initialized by TestMain")
	}
	return znBinary
}

type runRes struct {
	code   int
	stdout string
	stderr string
}

func runCmd(dir string, env []string, bin string, args ...string) runRes {
	return runCmdWithStdin(dir, env, "", bin, args...)
}

func runCmdWithStdin(dir string, env []string, stdin string, bin string, args ...string) runRes {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	} else {
		cmd.Env = cleanEnv(os.Environ())
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	return runRes{code: code, stdout: out.String(), stderr: errBuf.String()}
}

func realGit() string {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		norm := filepath.ToSlash(dir)
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "/usr/bin/git"
}

func cleanPath(pathVal string) string {
	parts := filepath.SplitList(pathVal)
	out := make([]string, 0, len(parts))
	for _, dir := range parts {
		norm := filepath.ToSlash(dir)
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func cleanEnv(base []string) []string {
	out := make([]string, 0, len(base)+2)
	for _, kv := range base {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == "ZN_DISPATCH" ||
			strings.HasPrefix(k, "ZN_DISPATCH_") ||
			k == "ZN_PUBLISH_BROKER" ||
			k == "ZN_STAGE_DIR" ||
			k == "ZN_APPROVE_SESSION" ||
			k == "ZN_LIVE" ||
			k == "ZN_TOP" ||
			k == "ZN_CWD" ||
			k == "ZN_CHECKOUT" ||
			k == "ZN_WRAP_ORIG_PATH" ||
			strings.HasPrefix(k, "GIT_") {
			continue
		}
		if k == "PATH" {
			out = append(out, "PATH="+cleanPath(v))
			continue
		}
		out = append(out, kv)
	}
	return append(out, "ZN_LIVE=off", "GOTELEMETRY=off")
}

func withEnv(base []string, k, v string) []string {
	prefix := k + "="
	out := make([]string, 0, len(base)+1)
	for _, kv := range base {
		if !strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}
	return append(out, prefix+v)
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGit(), args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv(os.Environ())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func writeExec(t *testing.T, path, content string) {
	t.Helper()
	writeFile(t, path, content)
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatalf("chmod %s: %v", path, err)
	}
}

func issueDoc(id, slug, problem string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: Fixture %s
slug: %s
raft: 
depends_on: []
emergent: false
design: ready
risk: normal
created: 2026-12-19
idea: challenged
status: prepared-quiet-copper-falcon
---

# %s: Fixture

## Problem
- %s

## Solution
- Fixture solution for %s.

## Design
- Fixture design for %s.

## Acceptance criteria
### Checked
- AC1: %s works

## Test plan
Mutants: mutants.md
`, id, id, slug, id, problem, id, id, id)
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func normalizeContractText(text string) string {
	n := strings.ReplaceAll(text, "\r\n", "\n")
	n = strings.ReplaceAll(n, "\r", "\n")
	if n != "" && !strings.HasSuffix(n, "\n") {
		n += "\n"
	}
	return n
}

func contractBodyOf(lines []string, heading string) string {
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
	contractDeclReF0598 = regexp.MustCompile(`(?m)\bcontractHeads\s*=\s*\[\]string\{([^}]*)\}`)
	contractHeadReF0598 = regexp.MustCompile(`"([^"]+)"`)
)

func contractHeadsF0598() []string {
	goDir := os.Getenv("F0598_GO_DIR")
	if goDir == "" {
		panic("f0598: F0598_GO_DIR is not set")
	}
	p := filepath.Join(goDir, "internal", "trackerfmt", "contract.go")
	raw, err := os.ReadFile(p)
	if err != nil {
		panic(fmt.Sprintf("f0598: read %s: %v", p, err))
	}
	m := contractDeclReF0598.FindStringSubmatch(string(raw))
	if m == nil {
		panic(fmt.Sprintf("f0598: contractHeads declaration missing in %s", p))
	}
	matches := contractHeadReF0598.FindAllStringSubmatch(m[1], -1)
	heads := make([]string, 0, len(matches))
	for _, hm := range matches {
		heads = append(heads, hm[1])
	}
	if len(heads) == 0 {
		panic(fmt.Sprintf("f0598: contractHeads declaration empty in %s", p))
	}
	return heads
}

// approvalText matches trackerfmt.BuildContract, HashContract, and query.RenderApproval exactly.
func approvalText(doc, checkSh, when, who string) string {
	norm := normalizeContractText(doc)
	lines := strings.Split(norm, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	heads := contractHeadsF0598()
	chunks := make([]string, 0, len(heads))
	for _, h := range heads {
		chunks = append(chunks, "## "+h+"\n"+contractBodyOf(lines, h))
	}
	design := normalizeContractText(strings.Join(chunks, "\n"))
	chk := normalizeContractText(checkSh)
	chk = strings.ReplaceAll(chk, "/issues/active/", "/issues/")
	chk = strings.ReplaceAll(chk, "/issues/done/", "/issues/")
	chk = strings.ReplaceAll(chk, "/rafts/active/", "/rafts/")
	chk = strings.ReplaceAll(chk, "/rafts/done/", "/rafts/")

	totalInput := fmt.Sprintf("design\n%d\n%s\ncheck.sh\n%d\n%s", len(design), design, len(chk), chk)
	total := sha256Hex(totalInput)
	parts := fmt.Sprintf("design=%s;check.sh=%s", sha256Hex(design), sha256Hex(chk))
	return fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n%s\t%s\t%s\t%s\n", when, who, total, parts)
}

type fixtureRepo struct {
	root   string
	origin string
	main   string
	other  string
	zn     string
}

func newFixture(t *testing.T, withOrigin bool) *fixtureRepo {
	t.Helper()
	base := t.TempDir()
	f := &fixtureRepo{
		root:   base,
		origin: filepath.Join(base, "origin.git"),
		main:   filepath.Join(base, "main"),
		other:  filepath.Join(base, "other"),
		zn:     buildZN(t),
	}
	if err := os.MkdirAll(f.main, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, f.main, "init", "-q", "-b", "main")
	gitRun(t, f.main, "config", "user.name", "Owner")
	gitRun(t, f.main, "config", "user.email", "owner@example.invalid")
	writeFile(t, filepath.Join(f.main, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(f.main, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n")
	writeFile(t, filepath.Join(f.main, ".trackers", "next"), "issue 50 seed-word\nraft 10 seed-raft\n")
	writeFile(t, filepath.Join(f.main, rootRel, "issues", "c0010", "c0010.md"), issueDoc("c0010", "first-item", "Problem c0010."))
	writeFile(t, filepath.Join(f.main, rootRel, "issues", "c0010", "check.sh"), checkSh)
	writeFile(t, filepath.Join(f.main, rootRel, "issues", "c0020", "c0020.md"), issueDoc("c0020", "second-item", "Problem c0020."))
	writeFile(t, filepath.Join(f.main, rootRel, "issues", "c0020", "check.sh"), checkSh)
	writeExec(t, filepath.Join(f.main, "zn"), "#!/usr/bin/env bash\nexec \""+f.zn+"\" \"$@\"\n")
	gitRun(t, f.main, "add", ".")
	gitRun(t, f.main, "commit", "-q", "-m", "seed")

	if withOrigin {
		gitRun(t, base, "init", "-q", "--bare", "-b", "main", f.origin)
		gitRun(t, f.main, "remote", "add", "origin", f.origin)
		gitRun(t, f.main, "push", "-q", "-u", "origin", "main")
		gitRun(t, base, "clone", "-q", f.origin, f.other)
		gitRun(t, f.other, "config", "user.name", "Owner")
		gitRun(t, f.other, "config", "user.email", "owner@example.invalid")
		writeExec(t, filepath.Join(f.other, "zn"), "#!/usr/bin/env bash\nexec \""+f.zn+"\" \"$@\"\n")
	}
	return f
}

func extractSection(doc, heading string) string {
	norm := normalizeContractText(doc)
	lines := strings.Split(norm, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.TrimSpace(contractBodyOf(lines, heading))
}

func stampIssue(t *testing.T, repoDir, id, slug, problem string) string {
	t.Helper()
	doc := issueDoc(id, slug, problem)
	p := filepath.Join(repoDir, rootRel, "issues", id, "approval.md")
	// Use `zn approve --check` format via approvalText; if query format differs, keep fixture honest.
	writeFile(t, p, approvalText(doc, checkSh, time.Now().UTC().Format("2006-01-02T15:04:05Z"), "Owner"))
	return p
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(line)
}

func TestF0598AC1_CLIValidationAndDispatchRefusal(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	baseEnv := cleanEnv(os.Environ())
	future := strconv.FormatInt(time.Now().Unix()+3600, 10)
	maxHorizon := strconv.FormatInt(time.Now().Unix()+129600, 10)
	tooFar := strconv.FormatInt(time.Now().Unix()+129601, 10)

	// ZN_DISPATCH=1 refused immediately with exit 2 and empty stdout (line 1 never printed before refusal).
	dispEnv := withEnv(baseEnv, "ZN_DISPATCH", "1")
	r := runCmd(f.main, dispEnv, f.zn, "approve", "--wait", "--until", future, "c0010")
	if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "ZN_DISPATCH") {
		t.Fatalf("ZN_DISPATCH=1: got code=%d stdout=%q stderr=%q, want 2, empty stdout, mentioning ZN_DISPATCH", r.code, r.stdout, r.stderr)
	}

	// --help exits 0 and mentions --wait, --until, --time; ./zn --help also lists approve --wait.
	help := runCmd(f.main, baseEnv, f.zn, "approve", "--help")
	if help.code != 0 || !strings.Contains(help.stdout, "--wait") || !strings.Contains(help.stdout, "--until") || !strings.Contains(help.stdout, "--time") {
		t.Fatalf("approve --help: code=%d stdout=%q stderr=%q", help.code, help.stdout, help.stderr)
	}
	topHelp := runCmd(f.main, baseEnv, f.zn, "--help")
	if topHelp.code != 0 || !strings.Contains(topHelp.stdout, "approve --wait") {
		t.Fatalf("zn --help: code=%d stdout=%q stderr=%q (missing approve --wait)", topHelp.code, topHelp.stdout, topHelp.stderr)
	}

	// Compute tooFar with safe margin and --time 1 so any bug fails in 1s without clock-rollover flakes.
	tooFar = strconv.FormatInt(time.Now().Unix()+129600+30, 10)
	farRes := runCmd(f.main, baseEnv, f.zn, "approve", "--wait", "--until", tooFar, "--time", "1", "c0010")
	if farRes.code != 2 {
		t.Errorf("until too far (%s): got code=%d stdout=%q stderr=%q, want 2", tooFar, farRes.code, farRes.stdout, farRes.stderr)
	}

	// Invalid, unbounded, duplicate, or incompatible args must exit 2.
	badCases := []struct {
		name string
		args []string
	}{
		{"no ids", []string{"approve", "--wait", "--until", future}},
		{"missing until", []string{"approve", "--wait", "c0010"}},
		{"time without until", []string{"approve", "--wait", "--time", "30", "c0010"}},
		{"empty until", []string{"approve", "--wait", "--until", "", "c0010"}},
		{"non-numeric until", []string{"approve", "--wait", "--until", "soon", "c0010"}},
		{"negative until", []string{"approve", "--wait", "--until", "-5", "c0010"}},
		{"zero until", []string{"approve", "--wait", "--until", "0", "c0010"}},
		{"duplicate until", []string{"approve", "--wait", "--until", future, "--until", future, "c0010"}},
		{"zero time", []string{"approve", "--wait", "--until", future, "--time", "0", "c0010"}},
		{"negative time", []string{"approve", "--wait", "--until", future, "--time", "-1", "c0010"}},
		{"time above max", []string{"approve", "--wait", "--until", future, "--time", "129601", "c0010"}},
		{"non-numeric time", []string{"approve", "--wait", "--until", future, "--time", "abc", "c0010"}},
		{"duplicate time", []string{"approve", "--wait", "--until", future, "--time", "10", "--time", "10", "c0010"}},
		{"raft id", []string{"approve", "--wait", "--until", future, "R0050"}},
		{"bad id", []string{"approve", "--wait", "--until", future, "not-an-id"}},
		{"with --check", []string{"approve", "--wait", "--check", "--until", future, "c0010"}},
		{"with --publish", []string{"approve", "--wait", "--publish", "--until", future, "c0010"}},
		{"with --queue", []string{"approve", "--wait", "--queue", "--until", future, "c0010"}},
		{"with --apply", []string{"approve", "--wait", "--apply", "20261219T000000Z-abcd", "--until", future, "c0010"}},
		{"with --bogus", []string{"approve", "--wait", "--bogus", "--until", future, "c0010"}},
		{"with --note", []string{"approve", "--wait", "--note", "x", "--until", future, "c0010"}},
		{"missing until value", []string{"approve", "--wait", "c0010", "--until"}},
	}
	for _, tc := range badCases {
		res := runCmd(f.main, baseEnv, f.zn, tc.args...)
		if res.code != 2 {
			t.Errorf("%s (%v): got code=%d stdout=%q stderr=%q, want 2", tc.name, tc.args, res.code, res.stdout, res.stderr)
		}
	}

	// Valid args with agent markers, non-TTY stdin, deduplicated IDs, flags after IDs, max horizon/time.
	stampIssue(t, f.main, "c0010", "first-item", "Problem c0010.")
	if chk := runCmd(f.main, baseEnv, f.zn, "approve", "c0010", "--check"); chk.code != 0 {
		t.Fatalf("fixture approval.md failed --check (code=%d): stdout=%q stderr=%q", chk.code, chk.stdout, chk.stderr)
	}
	agentEnv := withEnv(withEnv(baseEnv, "CLAUDECODE", "1"), "ANTIGRAVITY_AGENT", "1")
	ok := runCmd(f.main, agentEnv, f.zn, "approve", "c0010", "c0010", "--wait", "--until", maxHorizon, "--time", "129600")
	if ok.code != 0 {
		t.Fatalf("valid agent wait failed: code=%d stdout=%q stderr=%q", ok.code, ok.stdout, ok.stderr)
	}
	wantLine := "approval monitor: until " + maxHorizon
	if got := firstLine(ok.stdout); got != wantLine {
		t.Fatalf("first stdout line = %q, want %q", got, wantLine)
	}
}

func TestF0598AC2_ExitCodesAndExpiredDeadline(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	baseEnv := cleanEnv(os.Environ())

	// Pre-stamp c0010, then pass an already-past --until: must exit 3 BEFORE checking or fetching.
	stampIssue(t, f.main, "c0010", "first-item", "Problem c0010.")
	past := strconv.FormatInt(time.Now().Unix()-1, 10)
	rPast := runCmd(f.main, baseEnv, f.zn, "approve", "--wait", "--time", "30", "--until", past, "c0010")
	if rPast.code != 3 {
		t.Fatalf("past deadline with approved issue: got code=%d stdout=%q stderr=%q, want 3", rPast.code, rPast.stdout, rPast.stderr)
	}
	if got := firstLine(rPast.stdout); got != "approval monitor: until "+past {
		t.Fatalf("past deadline line 1 = %q, want %q", got, "approval monitor: until "+past)
	}

	// Already approved offline -> exit 0 immediately with zero git fetch calls.
	recDir := t.TempDir()
	fetchLog := filepath.Join(recDir, "git.log")
	writeExec(t, filepath.Join(recDir, "git"), fmt.Sprintf("#!/usr/bin/env bash\necho \"$*\" >> %q\nexec %q \"$@\"\n", fetchLog, realGit()))
	recEnv := withEnv(baseEnv, "PATH", recDir+string(os.PathListSeparator)+cleanPath(os.Getenv("PATH")))
	future := strconv.FormatInt(time.Now().Unix()+3600, 10)
	rOK := runCmd(f.main, recEnv, f.zn, "approve", "--wait", "--time", "30", "--until", future, "c0010", "c0010")
	if rOK.code != 0 {
		t.Fatalf("already approved: got code=%d stderr=%q, want 0", rOK.code, rOK.stderr)
	}
	if raw, err := os.ReadFile(fetchLog); err == nil && strings.Contains(string(raw), "fetch") {
		t.Fatalf("expected zero git fetch calls when already approved locally, got:\n%s", raw)
	}

	// Deadline expires before --time -> exit 3.
	soon := strconv.FormatInt(time.Now().Unix()+2, 10)
	rExp := runCmd(f.main, baseEnv, f.zn, "approve", "--wait", "--time", "30", "--until", soon, "c0020")
	if rExp.code != 3 {
		t.Fatalf("deadline expiry before --time: got code=%d stdout=%q stderr=%q, want 3", rExp.code, rExp.stdout, rExp.stderr)
	}

	// --time expires before --until -> exit 124.
	rArm := runCmd(f.main, baseEnv, f.zn, "approve", "--wait", "--time", "2", "--until", future, "c0020")
	if rArm.code != 124 {
		t.Fatalf("arm timeout before deadline: got code=%d stdout=%q stderr=%q, want 124", rArm.code, rArm.stdout, rArm.stderr)
	}

	// Tie: --until <= startedAt + --time -> exit 3 wins over 124.
	tie := strconv.FormatInt(time.Now().Unix()+2, 10)
	rTie := runCmd(f.main, baseEnv, f.zn, "approve", "--wait", "--time", "2", "--until", tie, "c0020")
	if rTie.code != 3 {
		t.Fatalf("tie deadline vs arm: got code=%d stdout=%q stderr=%q, want 3", rTie.code, rTie.stdout, rTie.stderr)
	}

	// SIGTERM exits cleanly with exact code 143; synchronize on stdout line 1 so handler registration cannot race.
	cmd := exec.Command(f.zn, "approve", "--wait", "--time", "30", "--until", future, "c0020")
	cmd.Dir = f.main
	cmd.Env = baseEnv
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(stdoutPipe).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "approval monitor: until ") {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("did not read deadline line before SIGTERM: line=%q err=%v", line, err)
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	waitErr := cmd.Wait()
	ee, ok := waitErr.(*exec.ExitError)
	if !ok || ee.ExitCode() != 143 {
		t.Fatalf("SIGTERM exit: got err=%v (code=%d), want exit code 143", waitErr, func() int {
			if ok {
				return ee.ExitCode()
			}
			return -1
		}())
	}
	if _, err := os.Stat(filepath.Join(f.main, rootRel, "issues", "c0020", "approval.md")); err == nil {
		t.Fatalf("wait must never create approval.md")
	}
}

func TestF0598AC3_LocalWatchFastExit(t *testing.T) {
	t.Parallel()
	f := newFixture(t, true)
	baseEnv := cleanEnv(os.Environ())
	future := strconv.FormatInt(time.Now().Unix()+3600, 10)

	// 1. Partial approval keeps waiting; second approval exits 0 within 1 second.
	cmd := exec.Command(f.zn, "approve", "--wait", "--time", "15", "--until", future, "c0010", "c0020")
	cmd.Dir = f.main
	cmd.Env = baseEnv
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	time.Sleep(300 * time.Millisecond)
	stampIssue(t, f.main, "c0010", "first-item", "Problem c0010.")
	select {
	case err := <-done:
		t.Fatalf("exited early after only 1 of 2 approvals: err=%v stdout=%q stderr=%q", err, out.String(), errBuf.String())
	case <-time.After(600 * time.Millisecond):
	}

	// Mutate c0010's contract while waiting, then approve c0020 -> must NOT exit 0!
	writeFile(t, filepath.Join(f.main, rootRel, "issues", "c0010", "c0010.md"), issueDoc("c0010", "first-item", "Problem c0010 changed."))
	stampIssue(t, f.main, "c0020", "second-item", "Problem c0020.")
	select {
	case err := <-done:
		t.Fatalf("exited despite invalidated c0010 contract: err=%v stdout=%q stderr=%q", err, out.String(), errBuf.String())
	case <-time.After(600 * time.Millisecond):
	}

	// Re-stamp c0010 with the updated doc -> must exit 0 within 1 second.
	updatedDoc := issueDoc("c0010", "first-item", "Problem c0010 changed.")
	start := time.Now()
	writeFile(t, filepath.Join(f.main, rootRel, "issues", "c0010", "approval.md"), approvalText(updatedDoc, checkSh, time.Now().UTC().Format("2006-01-02T15:04:05Z"), "Owner"))
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("wait failed after both approved: %v stdout=%q stderr=%q", err, out.String(), errBuf.String())
		}
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("local approval detection took %v, want <= 1s", elapsed)
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("wait did not exit within 5s after local approval")
	}

	// Same-second/same-mtime equal-length approval.md content rewrite: prove raw content bytes are checked, not only stat mtime/size.
	fSame := newFixture(t, false)
	validDoc := issueDoc("c0010", "first-item", "Problem c0010.")
	validText := approvalText(validDoc, checkSh, "2026-12-19T00:00:00Z", "Owner")
	badApproval := "# approval\nwhen\twho\thash\tparts\n2026-12-19T00:00:00Z\tOwner\t" + strings.Repeat("0", 64) + "\tdesign=" + strings.Repeat("0", 64) + ";check.sh=" + strings.Repeat("0", 64) + "\n"
	if len(badApproval) != len(validText) {
		t.Fatalf("fixture invariant broken: len(badApproval)=%d != len(validText)=%d", len(badApproval), len(validText))
	}
	appPath := filepath.Join(fSame.main, rootRel, "issues", "c0010", "approval.md")
	writeFile(t, appPath, badApproval)
	origInfo, err := os.Stat(appPath)
	if err != nil {
		t.Fatal(err)
	}
	origMod := origInfo.ModTime()
	sameCmd := exec.Command(fSame.zn, "approve", "--wait", "--time", "10", "--until", future, "c0010")
	sameCmd.Dir = fSame.main
	sameCmd.Env = baseEnv
	samePipe, err := sameCmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := sameCmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(samePipe).ReadString('\n'); err != nil {
		_ = sameCmd.Process.Kill()
		_ = sameCmd.Wait()
		t.Fatalf("same-mtime wait missing line 1: %v", err)
	}
	sameDone := make(chan error, 1)
	go func() { sameDone <- sameCmd.Wait() }()
	time.Sleep(250 * time.Millisecond)
	sameStart := time.Now()
	writeFile(t, appPath, validText)
	if err := os.Chtimes(appPath, origMod, origMod); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-sameDone:
		if err != nil {
			t.Fatalf("same-mtime rewrite wait failed: %v", err)
		}
		if elapsed := time.Since(sameStart); elapsed > time.Second {
			t.Fatalf("same-mtime rewrite detection took %v, want <= 1s", elapsed)
		}
	case <-time.After(5 * time.Second):
		_ = sameCmd.Process.Kill()
		t.Fatalf("same-mtime rewrite wait did not exit within 5s")
	}

	// Shared git-ref update: sibling worktree fetches refs/remotes/origin/main without touching f.main's working tree;
	// f.main's approve --wait detects the local ref change, syncs main, and exits 0 within 1s (well before the 60s remote tick).
	fRef := newFixture(t, true)
	sibWt := filepath.Join(fRef.main, ".worktree", "sibling-fetch")
	gitRun(t, fRef.main, "worktree", "add", "-q", "-b", "sibling-fetch", sibWt, "origin/main")
	refCmd := exec.Command(fRef.zn, "approve", "--wait", "--time", "15", "--until", future, "c0010")
	refCmd.Dir = fRef.main
	refCmd.Env = baseEnv
	refPipe, err := refCmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := refCmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(refPipe).ReadString('\n'); err != nil {
		_ = refCmd.Process.Kill()
		_ = refCmd.Wait()
		t.Fatalf("ref-watch wait missing line 1: %v", err)
	}
	refDone := make(chan error, 1)
	go func() { refDone <- refCmd.Wait() }()
	// Let t=0 remote fetch complete before pushing the approval commit from fRef.other.
	time.Sleep(500 * time.Millisecond)
	stampIssue(t, fRef.other, "c0010", "first-item", "Problem c0010.")
	gitRun(t, fRef.other, "add", ".")
	gitRun(t, fRef.other, "commit", "-q", "-m", "tracker: approve c0010")
	gitRun(t, fRef.other, "push", "-q", "origin", "main")
	refStart := time.Now()
	gitRun(t, sibWt, "fetch", "-q", "origin", "main")
	select {
	case err := <-refDone:
		if err != nil {
			t.Fatalf("ref-watch wait failed: %v", err)
		}
		if elapsed := time.Since(refStart); elapsed > time.Second {
			t.Fatalf("local refs/remotes/origin/main update detection took %v, want <= 1s", elapsed)
		}
	case <-time.After(5 * time.Second):
		_ = refCmd.Process.Kill()
		t.Fatalf("ref-watch wait did not exit within 5s after local refs/remotes/origin/main updated")
	}

	// 2. Non-main worktree: detects local approval within 1s and never moves HEAD.
	wt := filepath.Join(f.main, ".worktree", "prep-third-item")
	gitRun(t, f.main, "worktree", "add", "-q", "-b", "prep-third-item", wt, "origin/main")
	writeFile(t, filepath.Join(wt, rootRel, "issues", "c0030", "c0030.md"), issueDoc("c0030", "third-item", "Problem c0030."))
	writeFile(t, filepath.Join(wt, rootRel, "issues", "c0030", "check.sh"), checkSh)
	gitRun(t, wt, "add", ".")
	gitRun(t, wt, "commit", "-q", "-m", "prep c0030")
	wtHeadBefore := gitRun(t, wt, "rev-parse", "HEAD")

	// Advance origin/main while waiting in prep worktree.
	writeFile(t, filepath.Join(f.other, "advance.txt"), "moved\n")
	gitRun(t, f.other, "add", "advance.txt")
	gitRun(t, f.other, "commit", "-q", "-m", "advance")
	gitRun(t, f.other, "push", "-q", "origin", "main")

	// Wait on missing c0040? Test missing-then-created issue c0040 + c0030 in the same wait.
	wtCmd := exec.Command(f.zn, "approve", "--wait", "--time", "15", "--until", future, "c0030", "c0040")
	wtCmd.Dir = wt
	wtCmd.Env = baseEnv
	if err := wtCmd.Start(); err != nil {
		t.Fatal(err)
	}
	wtDone := make(chan error, 1)
	go func() { wtDone <- wtCmd.Wait() }()

	time.Sleep(300 * time.Millisecond)
	stampIssue(t, wt, "c0030", "third-item", "Problem c0030.")
	time.Sleep(300 * time.Millisecond)
	// Create c0040 and its approval.
	writeFile(t, filepath.Join(wt, rootRel, "issues", "c0040", "c0040.md"), issueDoc("c0040", "fourth-item", "Problem c0040."))
	writeFile(t, filepath.Join(wt, rootRel, "issues", "c0040", "check.sh"), checkSh)
	wtStart := time.Now()
	stampIssue(t, wt, "c0040", "fourth-item", "Problem c0040.")
	select {
	case err := <-wtDone:
		if err != nil {
			t.Fatalf("worktree wait failed: %v", err)
		}
		if elapsed := time.Since(wtStart); elapsed > time.Second {
			t.Fatalf("worktree local approval detection took %v, want <= 1s", elapsed)
		}
	case <-time.After(5 * time.Second):
		_ = wtCmd.Process.Kill()
		t.Fatalf("worktree wait did not exit after c0030 and c0040 approved")
	}
	if gotHead := gitRun(t, wt, "rev-parse", "HEAD"); gotHead != wtHeadBefore {
		t.Fatalf("worktree HEAD moved from %s to %s", wtHeadBefore, gotHead)
	}
}

func TestF0598AC4_RemoteFallbackCLI(t *testing.T) {
	t.Parallel()
	f := newFixture(t, true)
	baseEnv := cleanEnv(os.Environ())
	future := strconv.FormatInt(time.Now().Unix()+3600, 10)

	// 1. Recording git wrapper over a 2.5s unapproved wait: at most 1 fetch call.
	recDir := t.TempDir()
	fetchLog := filepath.Join(recDir, "git.log")
	writeExec(t, filepath.Join(recDir, "git"), fmt.Sprintf("#!/usr/bin/env bash\necho \"$*\" >> %q\nexec %q \"$@\"\n", fetchLog, realGit()))
	recEnv := withEnv(baseEnv, "PATH", recDir+string(os.PathListSeparator)+cleanPath(os.Getenv("PATH")))
	rWait := runCmd(f.main, recEnv, f.zn, "approve", "--wait", "--time", "3", "--until", future, "c0010")
	if rWait.code != 124 {
		t.Fatalf("expected 124, got %d stderr=%q", rWait.code, rWait.stderr)
	}
	rawLog, _ := os.ReadFile(fetchLog)
	fetches := 0
	pulls := 0
	for _, line := range strings.Split(string(rawLog), "\n") {
		if strings.Contains(line, "fetch") {
			fetches++
		}
		if strings.Contains(line, "pull") {
			pulls++
		}
	}
	if fetches != 1 {
		t.Fatalf("expected exactly 1 git fetch (t=0) during 3s wait, got %d:\n%s", fetches, rawLog)
	}
	if pulls != 0 {
		t.Fatalf("expected 0 git pull calls when HEAD == origin/main, got %d:\n%s", pulls, rawLog)
	}

	// 2. Push approvals to origin/main from f.other before starting --wait on f.main: t=0 fetch + sync exits 0.
	stampIssue(t, f.other, "c0010", "first-item", "Problem c0010.")
	stampIssue(t, f.other, "c0020", "second-item", "Problem c0020.")
	gitRun(t, f.other, "add", ".")
	gitRun(t, f.other, "commit", "-q", "-m", "tracker: approve c0010 c0020")
	gitRun(t, f.other, "push", "-q", "origin", "main")
	rRemote := runCmd(f.main, baseEnv, f.zn, "approve", "--wait", "--time", "10", "--until", future, "c0010", "c0020")
	if rRemote.code != 0 {
		t.Fatalf("remote approval not synced on main: code=%d stdout=%q stderr=%q", rRemote.code, rRemote.stdout, rRemote.stderr)
	}

	// 3. No origin: wait still works locally and exits 0 when approved.
	fNoOrigin := newFixture(t, false)
	cmd := exec.Command(fNoOrigin.zn, "approve", "--wait", "--time", "10", "--until", future, "c0010")
	cmd.Dir = fNoOrigin.main
	cmd.Env = baseEnv
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	time.Sleep(300 * time.Millisecond)
	stampIssue(t, fNoOrigin.main, "c0010", "first-item", "Problem c0010.")
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("no-origin wait failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("no-origin wait did not exit after local approval")
	}
}

func TestF0598AC4_RemoteIntervalFakeClock(t *testing.T) {
	t.Parallel()
	tmpGo := t.TempDir()
	if err := os.CopyFS(tmpGo, os.DirFS(goDir(t))); err != nil {
		t.Fatalf("copy go dir: %v", err)
	}
	probe := `package approve

import (
	"context"
	"testing"
	"time"
)

func TestF0598Interval_FakeClock60s(t *testing.T) {
	if DefaultWaitRemoteInterval != 60*time.Second {
		t.Fatalf("DefaultWaitRemoteInterval = %v, want 60s", DefaultWaitRemoteInterval)
	}
	if DefaultWaitArmTime != 7200 {
		t.Fatalf("DefaultWaitArmTime = %d, want 7200", DefaultWaitArmTime)
	}
	if MaxWaitSeconds != 129600 {
		t.Fatalf("MaxWaitSeconds = %d, want 129600", MaxWaitSeconds)
	}
	now := time.Unix(1_800_000_000, 0)
	var fetchAt []time.Duration
	syncCalls := 0
	advance := false
	start := now
	code := RunWaitLoop(context.Background(), WaitDeps{
		Now: func() time.Time { return now },
		Sleep: func(_ context.Context, d time.Duration) error {
			now = now.Add(d)
			return nil
		},
		Check: func() bool { return false },
		Snapshot: func() string { return "same" },
		Fetch: func(context.Context) {
			fetchAt = append(fetchAt, now.Sub(start))
			// Advance only on the 120s fetch tick.
			advance = len(fetchAt) == 3
		},
		IsMainWithAdvance: func(context.Context) bool { return advance },
		Sync: func(context.Context) { syncCalls++ },
	}, start.Add(185*time.Second).Unix(), 7200, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
	if code != 3 {
		t.Fatalf("code = %d, want 3", code)
	}
	want := []time.Duration{0, 60 * time.Second, 120 * time.Second, 180 * time.Second}
	if len(fetchAt) != len(want) {
		t.Fatalf("fetchAt = %v, want %v", fetchAt, want)
	}
	for i := range want {
		if fetchAt[i] != want[i] {
			t.Fatalf("fetchAt[%d] = %v, want %v (all=%v)", i, fetchAt[i], want[i], fetchAt)
		}
	}
	if syncCalls != 1 {
		t.Fatalf("syncCalls = %d, want 1 (only when IsMainWithAdvance true)", syncCalls)
	}
}

func TestF0598Interval_BoundariesAndBetweenTickSync(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	// Exact ParseWaitBounds horizon boundary: +129600 accepted, +129601 refused.
	if _, _, err := ParseWaitBounds(now, map[string][]string{"--until": {"1800129600"}}); err != nil {
		t.Fatalf("exact +129600 rejected: %v", err)
	}
	if _, _, err := ParseWaitBounds(now, map[string][]string{"--until": {"1800129601"}}); err == nil {
		t.Fatalf("+129601 accepted, want error")
	}
	// Already-expired deadline exits 3 with 0 Check and 0 Fetch calls.
	checks, fetches := 0, 0
	if got := RunWaitLoop(context.Background(), WaitDeps{
		Now:               func() time.Time { return now },
		Sleep:             func(context.Context, time.Duration) error { return nil },
		Check:             func() bool { checks++; return true },
		Snapshot:          func() string { return "s" },
		Fetch:             func(context.Context) { fetches++ },
		IsMainWithAdvance: func(context.Context) bool { return false },
		Sync:              func(context.Context) {},
	}, now.Unix(), 30, DefaultWaitLocalInterval, DefaultWaitRemoteInterval); got != 3 || checks != 0 || fetches != 0 {
		t.Fatalf("expired: code=%d checks=%d fetches=%d, want 3, 0, 0", got, checks, fetches)
	}
	// Immediate local pass exits 0 with 0 Fetch calls.
	fetches = 0
	if got := RunWaitLoop(context.Background(), WaitDeps{
		Now:               func() time.Time { return now },
		Sleep:             func(context.Context, time.Duration) error { return nil },
		Check:             func() bool { return true },
		Snapshot:          func() string { return "s" },
		Fetch:             func(context.Context) { fetches++ },
		IsMainWithAdvance: func(context.Context) bool { return false },
		Sync:              func(context.Context) {},
	}, now.Add(30*time.Second).Unix(), 30, DefaultWaitLocalInterval, DefaultWaitRemoteInterval); got != 0 || fetches != 0 {
		t.Fatalf("immediate pass: code=%d fetches=%d, want 0, 0", got, fetches)
	}
	// Exact tie (until == start + arm) exits 3 (deadline beats arm timeout 124).
	tieNow := now
	if got := RunWaitLoop(context.Background(), WaitDeps{
		Now: func() time.Time { return tieNow },
		Sleep: func(_ context.Context, d time.Duration) error {
			tieNow = tieNow.Add(d)
			return nil
		},
		Check:             func() bool { return false },
		Snapshot:          func() string { return "s" },
		Fetch:             func(context.Context) {},
		IsMainWithAdvance: func(context.Context) bool { return false },
		Sync:              func(context.Context) {},
	}, now.Add(2*time.Second).Unix(), 2, DefaultWaitLocalInterval, DefaultWaitRemoteInterval); got != 3 {
		t.Fatalf("exact tie: code=%d, want 3", got)
	}
	// Between-tick Snapshot change triggers IsMainWithAdvance -> Sync -> Check with zero extra Fetch calls.
	btNow := now
	snap := "old"
	synced := false
	btFetches := 0
	btSyncs := 0
	if got := RunWaitLoop(context.Background(), WaitDeps{
		Now: func() time.Time { return btNow },
		Sleep: func(_ context.Context, d time.Duration) error {
			btNow = btNow.Add(d)
			snap = "ref-updated"
			return nil
		},
		Check:             func() bool { return synced },
		Snapshot:          func() string { return snap },
		Fetch:             func(context.Context) { btFetches++ },
		IsMainWithAdvance: func(context.Context) bool { return snap == "ref-updated" && !synced },
		Sync:              func(context.Context) { synced = true; btSyncs++ },
	}, now.Add(30*time.Second).Unix(), 30, DefaultWaitLocalInterval, DefaultWaitRemoteInterval); got != 0 || btFetches != 1 || btSyncs != 1 {
		t.Fatalf("between-tick sync: code=%d fetches=%d syncs=%d, want 0, 1, 1", got, btFetches, btSyncs)
	}
}
`
	writeFile(t, filepath.Join(tmpGo, "internal", "cmd", "approve", "f0598_interval_test.go"), probe)
	res := runCmd(tmpGo, cleanEnv(os.Environ()), "go", "test", "-count=1", "-v", "-run", "^TestF0598Interval_", "./internal/cmd/approve")
	if res.code != 0 {
		t.Fatalf("fake-clock interval test failed (code=%d):\n%s\n%s", res.code, res.stdout, res.stderr)
	}
}

func TestF0598AC5_GuardBashAllowsWaitAndRefusesRecording(t *testing.T) {
	t.Parallel()
	zn := buildZN(t)
	top := repoTop(t)
	env := withEnv(cleanEnv(os.Environ()), "ZN_CHECKOUT", top)

	allowed := []struct {
		name    string
		payload string
	}{
		{"claude bg wrapped", fmt.Sprintf(`{"tool_name":"Bash","cwd":%q,"tool_input":{"command":"./zn run --time 7200 -- ./zn approve --wait --until 9999999999 c0010 c0020","run_in_background":true}}`, top)},
		{"claude bg direct", fmt.Sprintf(`{"tool_name":"Bash","cwd":%q,"tool_input":{"command":"./zn approve --wait --time 7200 --until 9999999999 c0010","run_in_background":true}}`, top)},
		{"agy bg wrapped", fmt.Sprintf(`{"hookEventName":"PreToolUse","cwd":%q,"toolCall":{"args":{"CommandLine":"./zn run --time 7200 -- ./zn approve --wait --until 9999999999 c0010","WaitMsBeforeAsync":500}}}`, top)},
		{"claude fg direct", fmt.Sprintf(`{"tool_name":"Bash","cwd":%q,"tool_input":{"command":"./zn approve --wait --until 9999999999 c0010"}}`, top)},
	}
	for _, tc := range allowed {
		res := runCmdWithStdin(top, env, tc.payload, zn, "guard-bash")
		if res.code != 0 || strings.Contains(res.stdout, `"deny"`) {
			t.Errorf("allowed %s refused (code=%d): stdout=%q stderr=%q", tc.name, res.code, res.stdout, res.stderr)
		}
	}

	refused := []struct {
		name string
		cmd  string
	}{
		{"bare record", "./zn approve c0010"},
		{"wait with apply", "./zn approve --wait --apply 20261120T184000Z-a1b2 --until 9999999999"},
		{"wait with publish", "./zn approve --wait --publish --until 9999999999 c0010"},
		{"note hides wait", "./zn approve c0010 --note --wait"},
		{"time hides apply", "./zn approve --wait --time --apply c0010"},
		{"apply before wait", "./zn approve --apply 20261120T184000Z-a1b2 --wait"},
		{"script wrapper", "script -q /dev/null ./zn approve c0010"},
		{"marker scrub", "unset CLAUDECODE; ./zn approve --wait --until 9999999999 c0010"},
		{"bare while loop", "while true; do git fetch -q origin; ./zn approve c0010 --check && exit 0; sleep 20; done"},
	}
	for _, tc := range refused {
		payload := fmt.Sprintf(`{"tool_name":"Bash","cwd":%q,"tool_input":{"command":%q,"run_in_background":true}}`, top, tc.cmd)
		res := runCmdWithStdin(top, env, payload, zn, "guard-bash")
		if res.code != 2 {
			t.Errorf("refused %s (%q) was allowed (code=%d): stdout=%q stderr=%q", tc.name, tc.cmd, res.code, res.stdout, res.stderr)
		}
	}
}

func TestF0598AC6_DocsUpdated(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	read := func(rel string) string {
		raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(raw)
	}

	agents := read("AGENTS.md")
	idx := strings.Index(agents, "**Approval monitor on wait:**")
	if idx < 0 {
		t.Fatalf("AGENTS.md missing **Approval monitor on wait:**")
	}
	para := agents[idx:]
	if end := strings.Index(para, "\n\n"); end >= 0 {
		para = para[:end]
	}
	for _, want := range []string{
		"./zn run --time 7200 -- ./zn approve --wait --until",
		"129600",
		"7200 seconds",
		"60-second",
		"1 second",
		"exit 124",
		"exit 3",
		"exit 0",
		"ZN_DISPATCH=1",
		"--check",
		"--wait",
		"run_in_background: true",
		"timeout: 7200000",
		"z-nile/skills/zz-rules/SKILL.md",
		"## Approval monitor on wait",
	} {
		if !strings.Contains(para, want) {
			t.Errorf("AGENTS.md approval monitor paragraph missing %q", want)
		}
	}
	for _, forbid := range []string{"sleep 20", "20 seconds", "while ["} {
		if strings.Contains(para, forbid) {
			t.Errorf("AGENTS.md approval monitor paragraph still contains %q", forbid)
		}
	}

	rules := read("z-nile/skills/zz-rules/SKILL.md")
	sec := extractSection(rules, "Approval monitor on wait")
	if sec == "" {
		t.Fatalf("zz-rules/SKILL.md missing ## Approval monitor on wait")
	}
	wantCmd := `./zn run --time 7200 -- ./zn approve --wait --until "$(( $(date +%s) + 129600 ))" <id1> [<id2> ...]`
	if !strings.Contains(sec, "```bash\n"+wantCmd+"\n```") {
		t.Errorf("zz-rules ## Approval monitor on wait missing canonical fenced command:\n%s", wantCmd)
	}
	for _, want := range []string{
		"1 second",
		"60-second",
		"git fetch -q origin",
		"./zn sync",
		"ZN_DISPATCH=1",
		"prep-",
		"./zn worktree",
		"main checkout",
		"run_in_background: true",
		"timeout: 7200000",
		"WaitMsBeforeAsync",
		"Monitor",
		"schedule",
		"approval monitor: until <epoch>",
		"18 arms",
		"exit `0`",
		"exit `124`",
		"exit `3`",
		"exit `2`",
	} {
		if !strings.Contains(sec, want) {
			t.Errorf("zz-rules ## Approval monitor on wait missing %q", want)
		}
	}
	for _, forbid := range []string{"sleep 20", "bash -c '", "while ["} {
		if strings.Contains(sec, forbid) {
			t.Errorf("zz-rules ## Approval monitor on wait still contains %q", forbid)
		}
	}
}
