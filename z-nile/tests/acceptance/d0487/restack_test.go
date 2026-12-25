package d0487_acceptance_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

const preparedStamp = "prepared-quiet-copper-falcon"

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
)

func znRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		return root
	}
	out, err := exec.Command(gitBin(), "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("cannot locate ZN_ROOT: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func znBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		root := znRoot(t)
		dir := os.Getenv("TMPDIR")
		if dir == "" {
			dir = filepath.Join(root, "z-nile", ".cache")
		}
		bin := filepath.Join(dir, "d0487-zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
		cmd.Dir = filepath.Join(root, "z-nile", "go")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn failed: %v\n%s", err, string(out))
			return
		}
		builtBin = bin
	})
	if buildErr != nil {
		t.Fatalf("%v", buildErr)
	}
	return builtBin
}

func gitBin() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

func stripWrapperBin(pathEnv string) string {
	var out []string
	for _, dir := range filepath.SplitList(pathEnv) {
		slash := filepath.ToSlash(filepath.Clean(dir))
		if dir != "" && !strings.HasSuffix(slash, "/z-nile/bin") && slash != "z-nile/bin" {
			out = append(out, dir)
		}
	}
	if len(out) == 0 {
		return "/usr/bin:/bin"
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

func cleanEnv(ghBin, home string) []string {
	path := ghBin + string(os.PathListSeparator) + stripWrapperBin(os.Getenv("PATH"))
	drop := map[string]bool{
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_DISPATCH_HOME": true, "ZN_DISPATCH_CLI": true,
		"ZN_AGENT_GH_TOKEN": true, "ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true,
		"ZN_STAGE_DIR": true, "ZN_STAGE_ROOT": true, "ZN_CLI": true,
		"ZN_APPROVE_SESSION": true, "ZN_TOP": true, "ZN_VIA": true,
		"ZN_CWD": true, "ZN_ACTOR": true, "ZN_REAL_GIT": true, "ZN_REAL_GH": true,
		"CLAUDECODE": true, "AI_AGENT": true,
		"CLAUDE_CODE_SESSION_ID": true, "CURSOR_AGENT": true, "GROK_SESSION_ID": true,
		"KIMI_SESSION_ID": true, "KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true,
		"ANTIGRAVITY_CONVERSATION_ID": true, "ANTIGRAVITY_APP_DATA_DIR": true,
	}
	out := make([]string, 0, len(os.Environ())+12)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] && k != "PATH" && k != "HOME" && k != "GIT_CONFIG_GLOBAL" && k != "GIT_CONFIG_NOSYSTEM" {
			out = append(out, kv)
		}
	}
	out = append(out,
		"PATH="+path,
		"HOME="+home,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_OPTIONAL_LOCKS=0",
		"ZN_LIVE=off",
		"ZN_TRAIN=off",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"ZN_SPEC_CACHE=off",
		"ZN_MEASURED=1",
		"PICKMAN_PUBLISH=1",
	)
	return out
}

type fix struct {
	t      *testing.T
	base   string
	origin string
	main   string
	other  string
	bin    string
	env    []string
}

func newFix(t *testing.T, issueIDs ...string) *fix {
	t.Helper()
	if len(issueIDs) == 0 {
		t.Fatal("newFix requires at least one issue ID")
	}
	top := znRoot(t)
	zn := znBinary(t)
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	other := filepath.Join(base, "other")
	home := filepath.Join(base, "home")
	ghDir := filepath.Join(base, "bin")
	for _, d := range []string{origin, mainDir, other, home, ghDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ghStub := filepath.Join(ghDir, "gh")
	ghScript := "#!/bin/sh\ncase \"$1 $2\" in\n" +
		"  \"pr list\") case \"$*\" in *number*) echo 1 ;; esac; exit 0 ;;\n" +
		"  \"pr create\") echo https://github.com/x/y/pull/1; exit 0 ;;\n" +
		"  \"pr view\") echo main; exit 0 ;;\n" +
		"esac\nexit 0\n"
	if err := os.WriteFile(ghStub, []byte(ghScript), 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fix{
		t:      t,
		base:   base,
		origin: origin,
		main:   mainDir,
		other:  other,
		bin:    zn,
		env:    cleanEnv(ghDir, home),
	}
	f.git(origin, "init", "-q", "--bare", "-b", "main")
	f.git(mainDir, "init", "-q", "-b", "main")
	f.git(mainDir, "config", "user.name", "d0487-test")
	f.git(mainDir, "config", "user.email", "d0487-test@example.invalid")

	f.copyTree(filepath.Join(top, "z-nile", "lib"), filepath.Join(mainDir, "z-nile", "lib"))
	f.copyTree(filepath.Join(top, "z-nile", "templates"), filepath.Join(mainDir, "z-nile", "templates"))
	f.writeExec("zn", fmt.Sprintf("#!/bin/sh\nexec '%s' \"$@\"\n", strings.ReplaceAll(zn, "'", "'\\''")))
	f.copyFile(filepath.Join(top, ".gitignore"), filepath.Join(mainDir, ".gitignore"))
	f.write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write(".trackers/next", "issue 50 alpha-bravo-charlie\nraft 20 delta-echo-foxtrot\n")

	orderLines := strings.Join(issueIDs, "\n")
	listed := strings.Join(issueIDs, ", ")
	raftDoc := fmt.Sprintf("---\nid: R0010\ntype: chore\ntitle: Restack fixture\nslug: restack-fixture\nsingle: false\nissues: [%s]\ndesign: ready\ncreated: 2026-11-29\nstatus: %s\n---\n\n# R0010\n\n## Order & dependencies\n%s\n", listed, preparedStamp, orderLines)
	checkSh := "#!/usr/bin/env bash\n" +
		"HERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
		"source \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\n" +
		"check \"AC1: ok\" true\n" +
		"finish\n"
	f.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc)
	f.writeExec(".trackers/z-nile/rafts/R0010/check.sh", checkSh)
	for i, id := range issueIDs {
		title := fmt.Sprintf("Task %d", i+1)
		if i == 0 {
			title = "alpha"
		} else if i == 1 {
			title = "beta"
		}
		doc := fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: %s\nslug: %s\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\ncreated: 2026-11-29\nstatus: %s\n---\n\n# %s\n\n## Problem\nTest problem.\n\n## Solution\nTest solution.\n\n## Design\nTest design.\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- ok\n", id, title, id, preparedStamp, id)
		f.write(".trackers/z-nile/issues/"+id+"/"+id+".md", doc)
		f.writeExec(".trackers/z-nile/issues/"+id+"/check.sh", checkSh)
		f.write(".trackers/z-nile/issues/"+id+"/acceptance/.gitkeep", "")
		f.write(".trackers/z-nile/issues/"+id+"/approval.md", approvalMd(f.t, doc, checkSh, "easy"))
	}
	f.write("z-nile/seed.txt", "seed\n")
	f.git(mainDir, "add", "-A")
	f.git(mainDir, "commit", "-qm", "seed fixture")
	f.git(mainDir, "remote", "add", "origin", origin)
	f.git(mainDir, "push", "-q", "-u", "origin", "main")

	f.git(base, "clone", "-q", origin, other)
	f.git(other, "config", "user.name", "d0487-other")
	f.git(other, "config", "user.email", "d0487-other@example.invalid")
	return f
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func normText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}

func sectionBody(doc, heading string) string {
	lines := strings.Split(normText(doc), "\n")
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
	var out []string
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "\n")
}

var (
	contractDeclReD0487 = regexp.MustCompile(`(?m)\bcontractHeads\s*=\s*\[\]string\{([^}]*)\}`)
	contractHeadReD0487 = regexp.MustCompile(`"([^"]+)"`)
)

func contractHeadsD0487(t *testing.T) []string {
	t.Helper()
	p := filepath.Join(znRoot(t), "z-nile", "go", "internal", "trackerfmt", "contract.go")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	m := contractDeclReD0487.FindStringSubmatch(string(raw))
	if m == nil {
		t.Fatalf("contractHeads declaration missing in %s", p)
	}
	matches := contractHeadReD0487.FindAllStringSubmatch(m[1], -1)
	heads := make([]string, 0, len(matches))
	for _, hm := range matches {
		heads = append(heads, hm[1])
	}
	if len(heads) == 0 {
		t.Fatalf("contractHeads declaration empty in %s", p)
	}
	return heads
}

func approvalMd(t *testing.T, doc, checkSh, risk string) string {
	t.Helper()
	heads := contractHeadsD0487(t)
	chunks := make([]string, 0, len(heads))
	for _, h := range heads {
		chunks = append(chunks, "## "+h+"\n"+sectionBody(doc, h))
	}
	design := normText(strings.Join(chunks, "\n"))
	canonChk := normText(checkSh)
	names := []string{"design", "check.sh"}
	parts := map[string]string{
		"design":   design,
		"check.sh": canonChk,
	}
	if risk != "" && risk != "normal" {
		names = append(names, "risk")
		parts["risk"] = risk
	}
	blobs := make([]string, 0, len(names))
	pcells := make([]string, 0, len(names))
	for _, name := range names {
		val := parts[name]
		blobs = append(blobs, fmt.Sprintf("%s\n%d\n%s", name, len(val), val))
		pcells = append(pcells, name+"="+sha256Hex(val))
	}
	full := sha256Hex(strings.Join(blobs, "\n"))
	return fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n2026-11-29T00:00:00Z\td0487-test\t%s\t%s\n", full, strings.Join(pcells, ";"))
}

func (f *fix) copyFile(src, dst string) {
	f.t.Helper()
	info, err := os.Stat(src)
	if err != nil {
		f.t.Fatalf("stat %s: %v", src, err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		f.t.Fatalf("read %s: %v", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, info.Mode()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fix) copyTree(src, dst string) {
	f.t.Helper()
	err := filepath.Walk(src, func(p string, info os.FileInfo, werr error) error {
		if werr != nil {
			return werr
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		f.copyFile(p, target)
		return nil
	})
	if err != nil {
		f.t.Fatalf("copyTree %s -> %s: %v", src, dst, err)
	}
}

func (f *fix) write(rel, content string) {
	f.t.Helper()
	p := filepath.Join(f.main, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fix) writeExec(rel, content string) {
	f.t.Helper()
	f.write(rel, content)
	if err := os.Chmod(filepath.Join(f.main, rel), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fix) writeIn(dir, rel, content string) {
	f.t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fix) run(dir, name string, args ...string) (string, int) {
	f.t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = f.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return string(out), ee.ExitCode()
		}
		f.t.Fatalf("run %s %v in %s: %v\n%s", name, args, dir, err, string(out))
	}
	return string(out), 0
}

func (f *fix) git(dir string, args ...string) string {
	f.t.Helper()
	out, code := f.run(dir, gitBin(), args...)
	if code != 0 {
		f.t.Fatalf("git %v in %s failed (%d):\n%s", args, dir, code, out)
	}
	return strings.TrimSpace(out)
}

func (f *fix) zn(dir string, args ...string) string {
	f.t.Helper()
	out, code := f.run(dir, f.bin, args...)
	if code != 0 {
		f.t.Fatalf("zn %v in %s failed (%d):\n%s", args, dir, code, out)
	}
	return strings.TrimSpace(out)
}

func (f *fix) advanceMain(rel, content, msg string) string {
	f.t.Helper()
	f.git(f.other, "pull", "-q", "origin", "main")
	f.writeIn(f.other, rel, content)
	f.git(f.other, "add", rel)
	f.git(f.other, "commit", "-qm", msg)
	f.git(f.other, "push", "-q", "origin", "main")
	return f.git(f.other, "rev-parse", "HEAD")
}

// TestAC1_UnfinishedLayerWithoutStartPreservesEarlierCommits verifies that an unfinished layer
// without a `tracker: start <R>` commit whose tip subject starts with `<issue>: ` preserves all
// earlier commits on the layer during `./zn restack`.
func TestAC1_UnfinishedLayerWithoutStartPreservesEarlierCommits(t *testing.T) {
	f := newFix(t, "c0010")
	f.zn(f.main, "ready", "R0010")
	wt := f.zn(f.main, "worktree", "R0010")
	f.git(wt, "switch", "-q", "-c", "R0010/1/c0010", "origin/main")
	f.writeIn(wt, "z-nile/wip1.txt", "wip 1\n")
	f.git(wt, "add", "z-nile/wip1.txt")
	f.git(wt, "commit", "-qm", "wip 1")
	f.writeIn(wt, "z-nile/wip2.txt", "wip 2\n")
	f.git(wt, "add", "z-nile/wip2.txt")
	f.git(wt, "commit", "-qm", "c0010: wip 2")
	f.git(wt, "push", "-q", "-u", "origin", "R0010/1/c0010")

	newMain := f.advanceMain("z-nile/main-moved.txt", "moved\n", "main moved")
	f.zn(wt, "restack", "R0010")

	f.git(wt, "fetch", "-q", "origin")
	logOut := f.git(wt, "log", "--reverse", "--format=%s", newMain+"..origin/R0010/1/c0010")
	got := strings.Split(logOut, "\n")
	if len(got) != 2 || got[0] != "wip 1" || got[1] != "c0010: wip 2" {
		t.Fatalf("restack dropped earlier commit on unfinished layer without tracker: start:\nwant: [wip 1, c0010: wip 2]\ngot:  %q", got)
	}
	if _, err := os.Stat(filepath.Join(wt, "z-nile", "wip1.txt")); err != nil {
		t.Fatalf("expected z-nile/wip1.txt to survive restack: %v", err)
	}
}

// TestAC2_UnfinishedLayerWithStartPreservesAllCommits guards the common case where an unfinished
// layer has a `tracker: start <R>` commit followed by multiple `<issue>: ` commits.
func TestAC2_UnfinishedLayerWithStartPreservesAllCommits(t *testing.T) {
	f := newFix(t, "c0010")
	f.zn(f.main, "ready", "R0010")
	wt := f.zn(f.main, "worktree", "R0010")
	f.zn(wt, "start", "R0010")
	f.writeIn(wt, "z-nile/a.txt", "a\n")
	f.git(wt, "add", "z-nile/a.txt")
	f.git(wt, "commit", "-qm", "c0010: first")
	f.writeIn(wt, "z-nile/b.txt", "b\n")
	f.git(wt, "add", "z-nile/b.txt")
	f.git(wt, "commit", "-qm", "c0010: second")
	f.git(wt, "push", "-q", "-u", "origin", "R0010/1/c0010")

	newMain := f.advanceMain("z-nile/main-moved.txt", "moved\n", "main moved")
	f.zn(wt, "restack", "R0010")

	f.git(wt, "fetch", "-q", "origin")
	logOut := f.git(wt, "log", "--reverse", "--format=%s", newMain+"..origin/R0010/1/c0010")
	got := strings.Split(logOut, "\n")
	if len(got) != 3 || !strings.HasPrefix(got[0], "tracker: start R0010") || got[1] != "c0010: first" || got[2] != "c0010: second" {
		t.Fatalf("restack altered unfinished layer commits with tracker: start:\ngot: %q", got)
	}
}

// TestAC3_FinishedLayerRebasesOnlyFinishCommit verifies that a finished layer stacked on a
// moved lower layer (including a post-finish metadata commit) still rebases only its own finish
// commit and post-finish commit without replaying the old lower layer commit.
func TestAC3_FinishedLayerRebasesOnlyFinishCommit(t *testing.T) {
	f := newFix(t, "c0010", "c0020")
	f.zn(f.main, "ready", "R0010")
	wt := f.zn(f.main, "worktree", "R0010")

	f.git(wt, "switch", "-q", "-c", "R0010/1/c0010", "origin/main")
	f.writeIn(wt, "z-nile/alpha.txt", "alpha\n")
	f.git(wt, "add", "z-nile/alpha.txt")
	f.git(wt, "commit", "-qm", "c0010: alpha")
	f.git(wt, "push", "-q", "-u", "origin", "R0010/1/c0010")

	f.git(wt, "switch", "-q", "-c", "R0010/2/c0020", "R0010/1/c0010")
	f.writeIn(wt, "z-nile/beta.txt", "beta\n")
	f.git(wt, "add", "z-nile/beta.txt")
	f.git(wt, "commit", "-qm", "c0020: beta")

	// Add a post-finish metadata commit on top of layer 2.
	f.writeIn(wt, ".trackers/z-nile/rafts/active/R0010/final-review-001.md", "# Final review 001\n\nVerdict: approve\n")
	f.git(wt, "add", ".trackers/z-nile/rafts/active/R0010/final-review-001.md")
	f.git(wt, "commit", "-qm", "R0010: review")
	f.git(wt, "push", "-q", "-u", "origin", "R0010/2/c0020")

	newMain := f.advanceMain("z-nile/main-moved.txt", "moved\n", "main moved")
	f.zn(wt, "restack", "R0010")

	f.git(wt, "fetch", "-q", "origin")
	l1Log := strings.Split(f.git(wt, "log", "--reverse", "--format=%s", newMain+"..origin/R0010/1/c0010"), "\n")
	if len(l1Log) != 1 || l1Log[0] != "c0010: alpha" {
		t.Fatalf("expected layer 1 to have only [c0010: alpha] above new main, got %q", l1Log)
	}
	l2Log := strings.Split(f.git(wt, "log", "--reverse", "--format=%s", "origin/R0010/1/c0010..origin/R0010/2/c0020"), "\n")
	if len(l2Log) != 2 || l2Log[0] != "c0020: beta" || l2Log[1] != "R0010: review" {
		t.Fatalf("expected layer 2 to have only [c0020: beta, R0010: review] above layer 1, got %q", l2Log)
	}
}
