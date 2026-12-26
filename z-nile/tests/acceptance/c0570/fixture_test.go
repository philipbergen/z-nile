package c0570acc

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const (
	fxRaft     = "R0001"
	fxIssue    = "c0001"
	fxLayer    = "R0001/1/c0001"
	fxIssueDir = ".trackers/pickman/issues/active/c0001"
	fxRaftDir  = ".trackers/pickman/rafts/active/R0001"
	fxTitle    = "sample layer"
	fxStamp    = "active-amber-cedar-river"
	fxSpecRel  = "acceptance/fixture_test.go"
	fxSpecBody = "package acc\n// original fixture\n"
	fxSpecEdit = "package acc\n// adapted for ZN_REAL_GIT\n"
	fxCheckSh  = "#!/usr/bin/env bash\nexit 0\n"
	fxRaftSh   = "#!/usr/bin/env bash\nexit 0\n"
)

type fxRepo struct {
	t      *testing.T
	origin string
	main   string
	znBin  string
	gitBin string
	env    []string
}

func realGit(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("ZN_REAL_GIT"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, cand := range []string{"/usr/bin/git", "/opt/homebrew/bin/git", "/usr/local/bin/git"} {
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("real git not found: %v", err)
	}
	return p
}

func znBinary(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("C0570_ZN_BIN")
	if bin == "" {
		t.Fatal("C0570_ZN_BIN is not set")
	}
	return bin
}

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("C0570_REPO_ROOT"); r != "" {
		return r
	}
	out, err := exec.Command(realGit(t), "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func issueDoc(overrides string) string {
	return "---\n" +
		"id: " + fxIssue + "\n" +
		"slug: sample\n" +
		"type: chore\n" +
		"risk: normal\n" +
		"design: ready\n" +
		"status: " + fxStamp + "\n" +
		"raft: " + fxRaft + "\n" +
		"title: " + fxTitle + "\n" +
		"---\n" +
		"# " + fxIssue + "\n\n" +
		"## Problem\n- Fix the sample.\n\n" +
		"## Solution\n- Update the sample.\n\n" +
		"## Design\n- Sample design.\n\n" +
		"## Regression guard\nOverrides: " + overrides + "\n\n" +
		"## Test plan\n- acceptance/fixture_test.go :: runs -> AC1\n\n" +
		"## Acceptance criteria\n\n### Checked\n- AC1: " + fxIssue + " ok\n"
}

func newFxRepo(t *testing.T, withSpec bool, specName string) *fxRepo {
	t.Helper()
	base := t.TempDir()
	home := filepath.Join(base, "home")
	tmp := filepath.Join(base, "tmp")
	for _, d := range []string{home, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitBin := realGit(t)
	env := []string{
		"PATH=/usr/bin:/bin:/usr/local/bin:/opt/homebrew/bin",
		"HOME=" + home,
		"TMPDIR=" + tmp,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=c0570",
		"GIT_AUTHOR_EMAIL=c0570@example.invalid",
		"GIT_COMMITTER_NAME=c0570",
		"GIT_COMMITTER_EMAIL=c0570@example.invalid",
		"GIT_OPTIONAL_LOCKS=0",
		"ZN_LIVE=off",
		"ZN_ACTOR=agent:test effort high",
		"ZN_REAL_GIT=" + gitBin,
		"PICKMAN_FENCE_SPECS=1",
	}
	r := &fxRepo{
		t:      t,
		origin: filepath.Join(base, "origin.git"),
		main:   filepath.Join(base, "main"),
		znBin:  znBinary(t),
		gitBin: gitBin,
		env:    env,
	}
	if err := os.MkdirAll(r.main, 0o755); err != nil {
		t.Fatal(err)
	}
	r.git(r.main, "init", "-q", "-b", "main")
	r.write("z-nile/projects.toml", "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n")
	r.write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n")
	r.write(".trackers/next", "issue 10 alpha-bravo-charlie\nraft 10 delta-echo-foxtrot\n")
	r.write(fxRaftDir+"/"+fxRaft+".md", "---\nid: "+fxRaft+"\nslug: sample-raft\ntitle: sample raft\nstatus: "+fxStamp+"\nissues: ["+fxIssue+"]\n---\n# "+fxRaft+"\n\n## Order & dependencies\n1. "+fxIssue+"\n")
	r.writeExec(fxRaftDir+"/check.sh", fxRaftSh)
	r.write(fxIssueDir+"/"+fxIssue+".md", issueDoc("none"))
	r.writeExec(fxIssueDir+"/check.sh", fxCheckSh)
	if withSpec {
		if specName == "" {
			specName = fxSpecRel
		}
		r.write(fxIssueDir+"/"+specName, fxSpecBody)
	}
	r.git(r.main, "add", "-A")
	r.git(r.main, "commit", "-q", "-m", "tracker: ready "+fxRaft+" sample raft")
	r.git(base, "init", "-q", "--bare", "-b", "main", r.origin)
	r.git(r.main, "remote", "add", "origin", r.origin)
	r.git(r.main, "push", "-q", "-u", "origin", "main")
	r.git(r.main, "remote", "set-head", "origin", "main")
	return r
}

func (r *fxRepo) startLayer() {
	r.t.Helper()
	r.git(r.main, "switch", "-q", "-c", fxLayer)
	r.git(r.main, "commit", "-q", "--allow-empty", "-m", "tracker: start "+fxRaft+" sample raft")
	r.write("work.txt", "hello\n")
	r.git(r.main, "add", "work.txt")
	r.git(r.main, "commit", "-q", "-m", "wip")
}

func (r *fxRepo) write(rel, content string) {
	r.t.Helper()
	p := filepath.Join(r.main, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *fxRepo) writeExec(rel, content string) {
	r.t.Helper()
	p := filepath.Join(r.main, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

func (r *fxRepo) commit(msg string) string {
	r.t.Helper()
	r.git(r.main, "add", "-A")
	r.git(r.main, "commit", "-q", "-m", msg)
	return r.git(r.main, "rev-parse", "HEAD")
}

func (r *fxRepo) writeTrace(finishSHA string) {
	r.t.Helper()
	doc, chk := fxIssueDir+"/"+fxIssue+".md", fxIssueDir+"/check.sh"
	r.write(fxRaftDir+"/trace.md",
		"# Trace: "+fxRaft+"\n\nCommit: "+finishSHA+"\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n"+
			"| "+fxIssue+":P1 | "+doc+":14 | "+chk+":2 | work.txt:1 |\n"+
			"| "+fxIssue+":S1 | "+doc+":17 | "+chk+":2 | work.txt:1 |\n"+
			"| "+fxIssue+":AC1 | "+doc+":31 | "+chk+":2 | work.txt:1 |\n"+
			"\n## Source files\n\n| file | claims |\n|---|---|\n| work.txt | "+fxIssue+":P1, "+fxIssue+":S1, "+fxIssue+":AC1 |\n")
}

func readContractHeads(t *testing.T) []string {
	t.Helper()
	p := filepath.Join(repoRoot(t), "z-nile", "go", "internal", "trackerfmt", "contract.go")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read contract.go: %v", err)
	}
	re := regexp.MustCompile(`contractHeads\s*=\s*\[\]string\{([^}]+)\}`)
	m := re.FindStringSubmatch(string(data))
	if len(m) < 2 {
		t.Fatalf("contractHeads declaration not found in %s", p)
	}
	quoted := regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1)
	heads := make([]string, 0, len(quoted))
	for _, q := range quoted {
		heads = append(heads, q[1])
	}
	if len(heads) == 0 {
		t.Fatalf("contractHeads list is empty in %s", p)
	}
	return heads
}

func (r *fxRepo) writeApproval() {
	r.t.Helper()
	docBytes, err := os.ReadFile(filepath.Join(r.main, filepath.FromSlash(fxIssueDir+"/"+fxIssue+".md")))
	if err != nil {
		r.t.Fatal(err)
	}
	chkBytes, err := os.ReadFile(filepath.Join(r.main, filepath.FromSlash(fxIssueDir+"/check.sh")))
	if err != nil {
		r.t.Fatal(err)
	}
	guessBytes, _ := os.ReadFile(filepath.Join(r.main, filepath.FromSlash(fxIssueDir+"/guesses.md")))
	norm := func(s string) string {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.ReplaceAll(s, "\r", "\n")
		if s != "" && !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		return s
	}
	canonCheck := func(s string) string {
		s = norm(s)
		s = strings.ReplaceAll(s, "/issues/active/", "/issues/")
		s = strings.ReplaceAll(s, "/issues/done/", "/issues/")
		s = strings.ReplaceAll(s, "/rafts/active/", "/rafts/")
		s = strings.ReplaceAll(s, "/rafts/done/", "/rafts/")
		return s
	}
	lines := strings.Split(norm(string(docBytes)), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	bodyOf := func(head string) string {
		start := -1
		for i, l := range lines {
			if l == "## "+head {
				start = i
				break
			}
		}
		if start < 0 {
			return ""
		}
		var out []string
		for i := start + 1; i < len(lines); i++ {
			if strings.HasPrefix(lines[i], "## ") {
				break
			}
			out = append(out, lines[i])
		}
		return strings.Join(out, "\n")
	}
	heads := readContractHeads(r.t)
	var chunks []string
	for _, h := range heads {
		chunks = append(chunks, "## "+h+"\n"+bodyOf(h))
	}
	parts := map[string]string{
		"design":   norm(strings.Join(chunks, "\n")),
		"check.sh": canonCheck(string(chkBytes)),
	}
	if ng := norm(string(guessBytes)); ng != "" {
		parts["guesses"] = ng
	}
	rank := func(n string) int {
		switch n {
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
	var names []string
	for n := range parts {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		ri, rj := rank(names[i]), rank(names[j])
		if ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
	sha := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:])
	}
	var hashChunks []string
	var cellParts []string
	for _, n := range names {
		t := parts[n]
		hashChunks = append(hashChunks, fmt.Sprintf("%s\n%d\n%s", n, len(t), t))
		cellParts = append(cellParts, n+"="+sha(t))
	}
	fullHash := sha(strings.Join(hashChunks, "\n"))
	r.write(fxIssueDir+"/approval.md", "# approval\nwhen\twho\thash\tparts\n2026-12-21T00:00:00Z\tc0570\t"+fullHash+"\t"+strings.Join(cellParts, ";")+"\n")
}

func (r *fxRepo) writeGuess(rel, why string) {
	r.t.Helper()
	r.write(fxIssueDir+"/guesses.md",
		"# guesses\n- G1 (build, 2026-12-21): "+rel+" sandbox quirk Chose: minimal fixture adaptation preserving AC1 Why: "+why+"\n")
}

func (r *fxRepo) writeReview(body string) {
	r.t.Helper()
	r.write(fxRaftDir+"/final-review-001.md", body)
}

func (r *fxRepo) git(dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command(r.gitBin, args...)
	cmd.Dir = dir
	cmd.Env = r.env
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		r.t.Fatalf("git %v: %v\nstdout=%s\nstderr=%s", args, err, out.String(), errOut.String())
	}
	return strings.TrimSpace(out.String())
}

func (r *fxRepo) zn(args ...string) (int, string, string) {
	r.t.Helper()
	cmd := exec.Command(r.znBin, args...)
	cmd.Dir = r.main
	cmd.Env = r.env
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			r.t.Fatalf("zn %v: %v", args, err)
		}
	}
	return code, out.String(), errOut.String()
}

func (r *fxRepo) finalize(reviewBody string) {
	r.t.Helper()
	r.write("work.txt", "updated\n")
	r.commit("wip2")
	code, out, errOut := r.zn("finish", fxIssue)
	if code != 0 {
		r.t.Fatalf("finish %s failed: code=%d\nstdout=%s\nstderr=%s", fxIssue, code, out, errOut)
	}
	finishSHA := r.git(r.main, "rev-parse", "HEAD")
	r.writeTrace(finishSHA)
	r.writeReview(reviewBody)
	r.commit(fxRaft + ": final review and trace")
	r.git(r.main, "push", "-q", "origin", fxLayer)
}
