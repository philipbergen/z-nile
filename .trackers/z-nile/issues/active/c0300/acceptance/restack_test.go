package c0300_acceptance_test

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

const (
	preparedStamp = "prepared-quiet-copper-falcon"
	layerName     = "R0010/1/c0010"
)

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
		bin := filepath.Join(dir, "c0300-zn")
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
	out := make([]string, 0, len(os.Environ())+14)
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
		"PICKMAN_FENCE_SPECS=1",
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
	wt     string
	bin    string
	env    []string
}

const fixtureCheckSh = "#!/usr/bin/env bash\n" +
	"HERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
	"top=\"$(git -C \"$HERE\" rev-parse --show-toplevel)\"\n" +
	"source \"$top/z-nile/lib/ac.sh\"\n" +
	"if [[ -f \"$top/z-nile/kill.txt\" || -f \"$top/.cache/c0300-kill\" ]]; then kill -9 \"$PPID\"; exit 1; fi\n" +
	"check \"AC1: not red\" test ! -f \"$top/z-nile/red.txt\"\n" +
	"finish\n"

func sharedContent(line10 string) string {
	lines := make([]string, 0, 20)
	for i := 1; i <= 20; i++ {
		if i == 10 {
			lines = append(lines, line10)
		} else {
			lines = append(lines, fmt.Sprintf("line%d = %d", i, i))
		}
	}
	return strings.Join(lines, "\n") + "\n"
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
	contractDeclRe = regexp.MustCompile(`(?m)\bcontractHeads\s*=\s*\[\]string\{([^}]*)\}`)
	contractHeadRe = regexp.MustCompile(`"([^"]+)"`)
)

func contractHeads(t *testing.T) []string {
	t.Helper()
	p := filepath.Join(znRoot(t), "z-nile", "go", "internal", "trackerfmt", "contract.go")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	m := contractDeclRe.FindStringSubmatch(string(raw))
	if m == nil {
		t.Fatalf("contractHeads declaration missing in %s", p)
	}
	matches := contractHeadRe.FindAllStringSubmatch(m[1], -1)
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
	heads := contractHeads(t)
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
	return fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n2026-11-29T00:00:00Z\tc0300-test\t%s\t%s\n", full, strings.Join(pcells, ";"))
}

func newFix(t *testing.T) *fix {
	t.Helper()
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
	f.git(mainDir, "config", "user.name", "c0300-test")
	f.git(mainDir, "config", "user.email", "c0300-test@example.invalid")

	f.copyTree(filepath.Join(top, "z-nile", "lib"), filepath.Join(mainDir, "z-nile", "lib"))
	f.copyTree(filepath.Join(top, "z-nile", "templates"), filepath.Join(mainDir, "z-nile", "templates"))
	f.writeExec("zn", fmt.Sprintf("#!/bin/sh\nexec '%s' \"$@\"\n", strings.ReplaceAll(zn, "'", "'\\''")))
	f.copyFile(filepath.Join(top, ".gitignore"), filepath.Join(mainDir, ".gitignore"))
	f.write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write(".trackers/next", "issue 50 alpha-bravo-charlie\nraft 20 delta-echo-foxtrot\n")

	raftDoc := fmt.Sprintf("---\nid: R0010\ntype: chore\ntitle: Restack fixture\nslug: restack-fixture\nsingle: false\nissues: [c0010]\ndesign: ready\ncreated: 2026-11-29\nstatus: %s\n---\n\n# R0010\n\n## Order & dependencies\nc0010\n", preparedStamp)
	issueDoc := fmt.Sprintf("---\nid: c0010\ntype: chore\ntitle: alpha\nslug: c0010\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\ncreated: 2026-11-29\nstatus: %s\n---\n\n# c0010\n\n## Problem\nTest problem.\n\n## Solution\nTest solution.\n\n## Design\nTest design.\n\n## Acceptance criteria\n- AC1: not red\n\n## Test plan\n- ok\n", preparedStamp)

	f.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc)
	f.writeExec(".trackers/z-nile/rafts/R0010/check.sh", fixtureCheckSh)
	f.write(".trackers/z-nile/issues/c0010/c0010.md", issueDoc)
	f.writeExec(".trackers/z-nile/issues/c0010/check.sh", fixtureCheckSh)
	f.write(".trackers/z-nile/issues/c0010/acceptance/.gitkeep", "")
	f.write(".trackers/z-nile/issues/c0010/approval.md", approvalMd(f.t, issueDoc, fixtureCheckSh, "easy"))
	f.writeExec("z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	f.write("z-nile/shared.txt", sharedContent("line10 = 10"))
	f.git(mainDir, "add", "-A")
	f.git(mainDir, "commit", "-qm", "seed fixture")
	f.git(mainDir, "remote", "add", "origin", origin)
	f.git(mainDir, "push", "-q", "-u", "origin", "main")

	f.git(base, "clone", "-q", origin, other)
	f.git(other, "config", "user.name", "c0300-other")
	f.git(other, "config", "user.email", "c0300-other@example.invalid")

	f.zn(mainDir, "ready", "R0010")
	f.wt = f.zn(mainDir, "worktree", "R0010")
	f.zn(f.wt, "start", "R0010")
	return f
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

func (f *fix) work(name string, push bool) {
	f.t.Helper()
	f.writeIn(f.wt, "z-nile/"+name+".txt", name+"\n")
	if push {
		f.zn(f.wt, "commit", "-m", "c0010: "+name, "--issue", "c0010")
	} else {
		f.git(f.wt, "add", "z-nile/"+name+".txt")
		f.git(f.wt, "commit", "-qm", "c0010: "+name)
	}
}

func (f *fix) advanceMain(add map[string]string, drop []string, msg string, moves map[string]string) string {
	f.t.Helper()
	f.git(f.other, "switch", "-q", "main")
	f.git(f.other, "pull", "-q", "origin", "main")
	for from, to := range moves {
		f.git(f.other, "mv", from, to)
	}
	for rel, content := range add {
		f.writeIn(f.other, rel, content)
	}
	for _, rel := range drop {
		f.git(f.other, "rm", "-q", rel)
	}
	f.git(f.other, "add", "-A")
	f.git(f.other, "commit", "-qm", msg)
	f.git(f.other, "push", "-q", "origin", "main")
	return f.git(f.other, "rev-parse", "HEAD")
}

// held summarizes each commit on ref above base by subject and +/- patch lines (path-independent).
func (f *fix) held(base, ref string) string {
	f.t.Helper()
	shas := f.git(f.wt, "rev-list", "--reverse", base+".."+ref)
	if shas == "" {
		return ""
	}
	var out []string
	for _, sha := range strings.Split(shas, "\n") {
		if sha == "" {
			continue
		}
		subj := f.git(f.wt, "log", "-1", "--format=%s", sha)
		patch := f.git(f.wt, "diff-tree", "-p", "-U0", "--no-commit-id", "-r", sha)
		lines := []string{subj}
		for _, line := range strings.Split(patch, "\n") {
			if (strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++")) ||
				(strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---")) {
				lines = append(lines, "  "+line)
			}
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	return strings.Join(out, "\n")
}

func (f *fix) remoteTip() string {
	f.t.Helper()
	return f.git(f.origin, "rev-parse", "refs/heads/"+layerName)
}

func (f *fix) isAncestor(a, b string) bool {
	_, code := f.run(f.wt, gitBin(), "merge-base", "--is-ancestor", a, b)
	return code == 0
}

// TestAC1_RestackKeepsEveryCommitOfUnfinishedLayer verifies that restacking an unfinished layer
// (including an unpushed commit and a rename on main) keeps every commit in order with the same
// subject and change, on top of the new main, and pushes that tip to origin.
func TestAC1_RestackKeepsEveryCommitOfUnfinishedLayer(t *testing.T) {
	f := newFix(t)
	f.work("one", true)
	f.work("two", true)
	f.writeIn(f.wt, "z-nile/shared.txt", sharedContent("line10 = layer"))
	f.zn(f.wt, "commit", "-m", "c0010: edit shared", "--issue", "c0010")
	f.work("unpushed", false)

	f.git(f.wt, "fetch", "-q", "origin")
	before := f.held("origin/main", layerName)
	newMain := f.advanceMain(
		map[string]string{"z-nile/other.txt": "other\n"},
		nil,
		"main moves and renames shared.txt",
		map[string]string{"z-nile/shared.txt": "z-nile/common.txt"},
	)

	out, code := f.run(f.wt, f.bin, "restack", "R0010")
	if code != 0 {
		t.Fatalf("restack R0010 failed (%d):\n%s", code, out)
	}
	f.git(f.wt, "fetch", "-q", "origin")
	localTip := f.git(f.wt, "rev-parse", layerName)
	remoteTip := f.remoteTip()
	if localTip != remoteTip {
		t.Fatalf("origin tip %s != local tip %s", remoteTip, localTip)
	}
	if !f.isAncestor(newMain, localTip) {
		t.Fatalf("new main %s is not an ancestor of %s", newMain, localTip)
	}
	if after := f.held(newMain, localTip); after != before {
		t.Fatalf("restack changed layer commits:\nBEFORE:\n%s\nAFTER:\n%s", before, after)
	}
}

// TestAC2_RestackRefusesEmptyOrDivergedLayerUnchanged verifies that a commit whose change is
// already on main and an untrusted diverged origin copy both refuse the layer without changing
// the local branch or its remote, naming what to do.
func TestAC2_RestackRefusesEmptyOrDivergedLayerUnchanged(t *testing.T) {
	f := newFix(t)
	f.work("one", true)
	f.work("dup", false)
	f.git(f.wt, "push", "-q", "origin", layerName)
	f.work("three", true)

	// (a) Duplicate change already on main: refuse unchanged before moving refs.
	origLocal := f.git(f.wt, "rev-parse", layerName)
	origRemote := f.remoteTip()
	f.advanceMain(map[string]string{"z-nile/dup.txt": "dup\n"}, nil, "main has dup", nil)

	out, code := f.run(f.wt, f.bin, "restack", "R0010")
	if code == 0 {
		t.Fatalf("expected refusal for emptied commit, got success:\n%s", out)
	}
	lower := strings.ToLower(out)
	for _, want := range []string{layerName, "c0010: dup", "empty", "nothing was changed", "./zn restack R0010"} {
		if !strings.Contains(lower, strings.ToLower(want)) {
			t.Fatalf("expected %q in refusal output, got:\n%s", want, out)
		}
	}
	if got := f.git(f.wt, "rev-parse", layerName); got != origLocal {
		t.Fatalf("refusal moved local branch: before=%s after=%s", origLocal, got)
	}
	if got := f.remoteTip(); got != origRemote {
		t.Fatalf("refusal moved remote branch: before=%s after=%s", origRemote, got)
	}
	if st := f.git(f.wt, "status", "--porcelain"); st != "" {
		t.Fatalf("refusal left dirty worktree:\n%s", st)
	}

	// (a2) Partially emptied two-file commit: commit count does not drop when main already has
	// partial.txt, so only ChangeKey/KeepsCommits catches it.
	f.advanceMain(nil, []string{"z-nile/dup.txt"}, "main drops dup before partial", nil)
	f.writeIn(f.wt, "z-nile/partial.txt", "partial\n")
	f.writeIn(f.wt, "z-nile/keep-with-partial.txt", "keep\n")
	f.git(f.wt, "add", "z-nile/partial.txt", "z-nile/keep-with-partial.txt")
	f.git(f.wt, "commit", "-qm", "c0010: partial")
	f.git(f.wt, "push", "-q", "origin", layerName)
	origLocal = f.git(f.wt, "rev-parse", layerName)
	origRemote = f.remoteTip()
	f.advanceMain(map[string]string{"z-nile/partial.txt": "partial\n"}, nil, "main has partial", nil)

	out, code = f.run(f.wt, f.bin, "restack", "R0010")
	if code == 0 {
		t.Fatalf("expected refusal for partially emptied commit, got success:\n%s", out)
	}
	lower = strings.ToLower(out)
	for _, want := range []string{layerName, "c0010: partial", "nothing was changed", "./zn restack R0010"} {
		if !strings.Contains(lower, strings.ToLower(want)) {
			t.Fatalf("expected %q in partial refusal output, got:\n%s", want, out)
		}
	}
	if got := f.git(f.wt, "rev-parse", layerName); got != origLocal {
		t.Fatalf("partial refusal moved local branch: before=%s after=%s", origLocal, got)
	}
	if got := f.remoteTip(); got != origRemote {
		t.Fatalf("partial refusal moved remote branch: before=%s after=%s", origRemote, got)
	}
	if st := f.git(f.wt, "status", "--porcelain"); st != "" {
		t.Fatalf("partial refusal left dirty worktree:\n%s", st)
	}

	// (b) Untrusted diverged origin copy: refuse unchanged.
	f.advanceMain(nil, []string{"z-nile/partial.txt"}, "main drops partial", nil)
	f.git(f.other, "fetch", "-q", "origin")
	f.git(f.other, "switch", "-q", "-c", "elsewhere", "origin/"+layerName)
	f.writeIn(f.other, "z-nile/elsewhere.txt", "elsewhere\n")
	f.git(f.other, "add", "z-nile/elsewhere.txt")
	f.git(f.other, "commit", "-qm", "c0010: elsewhere")
	f.git(f.other, "push", "-q", "origin", "elsewhere:"+layerName)
	f.work("local-only", false)

	origLocal = f.git(f.wt, "rev-parse", layerName)
	origRemote = f.remoteTip()
	out, code = f.run(f.wt, f.bin, "restack", "R0010")
	if code == 0 {
		t.Fatalf("expected refusal for diverged origin branch, got success:\n%s", out)
	}
	lower = strings.ToLower(out)
	if !strings.Contains(lower, strings.ToLower(layerName)) || !strings.Contains(lower, "nothing was changed") {
		t.Fatalf("expected layer name and 'nothing was changed' in refusal, got:\n%s", out)
	}
	if got := f.git(f.wt, "rev-parse", layerName); got != origLocal {
		t.Fatalf("diverged refusal moved local branch: before=%s after=%s", origLocal, got)
	}
	if got := f.remoteTip(); got != origRemote {
		t.Fatalf("diverged refusal moved remote branch: before=%s after=%s", origRemote, got)
	}
}

// TestAC3_RestackInterruptedOrRedNeverMissingCommit verifies that neither a red check nor a
// restack killed during check.sh leaves local or remote missing any commit, and that the next
// restack after a killed run finishes cleanly with no hand repair.
func TestAC3_RestackInterruptedOrRedNeverMissingCommit(t *testing.T) {
	f := newFix(t)
	f.work("one", true)
	f.work("two", true)
	f.work("three", true)
	f.git(f.wt, "fetch", "-q", "origin")
	beforeBase := f.git(f.wt, "rev-parse", "origin/main")
	before := f.held(beforeBase, layerName)
	origLocal := f.git(f.wt, "rev-parse", layerName)
	origRemote := f.remoteTip()

	// (a) Red check: origin untouched, local holds every commit, --abort restores origLocal.
	redMain := f.advanceMain(map[string]string{"z-nile/red.txt": "red\n"}, nil, "main turns check red", nil)
	out, code := f.run(f.wt, f.bin, "restack", "R0010")
	if code == 0 {
		t.Fatalf("expected red check failure, got success:\n%s", out)
	}
	if got := f.remoteTip(); got != origRemote {
		t.Fatalf("red check pushed remote: before=%s after=%s", origRemote, got)
	}
	checkBase := beforeBase
	if f.isAncestor(redMain, f.git(f.wt, "rev-parse", layerName)) {
		checkBase = redMain
	}
	if after := f.held(checkBase, layerName); after != before {
		t.Fatalf("red check lost or altered commits:\nBEFORE:\n%s\nAFTER:\n%s", before, after)
	}
	f.zn(f.wt, "restack", "R0010", "--abort")
	if got := f.git(f.wt, "rev-parse", layerName); got != origLocal {
		t.Fatalf("--abort did not restore local tip: want=%s got=%s", origLocal, got)
	}

	// (b) Killed during check.sh: origin untouched, local not missing commits, next restack recovers.
	killMain := f.advanceMain(map[string]string{"z-nile/kill.txt": "kill\n"}, []string{"z-nile/red.txt"}, "main kills check", nil)
	_, code = f.run(f.wt, f.bin, "restack", "R0010")
	if code == 0 {
		t.Fatalf("expected killed restack to fail")
	}
	if got := f.remoteTip(); got != origRemote {
		t.Fatalf("killed restack pushed remote: before=%s after=%s", origRemote, got)
	}
	killBase := beforeBase
	if f.isAncestor(killMain, f.git(f.wt, "rev-parse", layerName)) {
		killBase = killMain
	}
	if after := f.held(killBase, layerName); after != before {
		t.Fatalf("killed restack left local missing commits:\nBEFORE:\n%s\nAFTER:\n%s", before, after)
	}

	recoveredMain := f.advanceMain(nil, []string{"z-nile/kill.txt"}, "main stops killing check", nil)
	out, code = f.run(f.wt, f.bin, "restack", "R0010")
	if code != 0 {
		t.Fatalf("recovery restack failed (%d):\n%s", code, out)
	}
	f.git(f.wt, "fetch", "-q", "origin")
	if f.remoteTip() != f.git(f.wt, "rev-parse", layerName) {
		t.Fatalf("recovery restack did not push matching tip to origin")
	}
	if after := f.held(recoveredMain, layerName); after != before {
		t.Fatalf("recovery restack altered commits:\nBEFORE:\n%s\nAFTER:\n%s", before, after)
	}
}

// TestAC4_FinishNamesRestackWhichUnblocksFinish verifies that finish on a layer behind its
// lower layer names `./zn restack R0010`, that running it moves the layer onto the new base with
// no hand rebase while keeping every commit, and that finish then succeeds.
func TestAC4_FinishNamesRestackWhichUnblocksFinish(t *testing.T) {
	f := newFixTwoLayers(t)
	f.zn(f.wt, "finish", "c0010")
	l1 := "R0010/1/c0010"
	l2 := "R0010/2/c0020"
	f.zn(f.wt, "start", "R0010")
	f.writeIn(f.wt, "z-nile/l2-one.txt", "one\n")
	f.zn(f.wt, "commit", "-m", "c0020: one", "--issue", "c0020")
	f.writeIn(f.wt, "z-nile/l2-two.txt", "two\n")
	f.git(f.wt, "add", "z-nile/l2-two.txt")
	f.git(f.wt, "commit", "-qm", "c0020: two")
	f.git(f.wt, "fetch", "-q", "origin")
	before := f.held(l1, l2)

	// Move main and restack layer 1 so layer 2 is behind the layer below.
	f.advanceMain(map[string]string{"z-nile/main-moved.txt": "moved\n"}, nil, "main moved", nil)
	f.git(f.wt, "switch", "-q", l1)
	f.zn(f.wt, "restack", "R0010")
	// Note: restack R0010 above may already restack both layers; simulate only layer 1 moving ahead
	// by resetting layer 2 back to its pre-restack base so finish sees layer 2 behind layer 1.
	f.git(f.wt, "switch", "-q", l2)
	f.git(f.wt, "reset", "-q", "--hard", "HEAD")
	l1Tip := f.git(f.wt, "rev-parse", l1)
	if f.isAncestor(l1Tip, l2) {
		// Advance layer 1 by a post-finish metadata commit so layer 2 sits behind layer 1.
		f.git(f.wt, "switch", "-q", l1)
		f.writeIn(f.wt, ".trackers/z-nile/rafts/active/R0010/final-review-001.md", "# review\n")
		f.git(f.wt, "add", ".trackers/z-nile/rafts/active/R0010/final-review-001.md")
		f.git(f.wt, "commit", "-qm", "R0010: review note")
		f.git(f.wt, "push", "-q", "origin", l1)
		l1Tip = f.git(f.wt, "rev-parse", l1)
		f.git(f.wt, "switch", "-q", l2)
	}

	out, code := f.run(f.wt, f.bin, "finish", "c0020")
	if code == 0 {
		t.Fatalf("expected finish on behind-layer branch to refuse, got success:\n%s", out)
	}
	if !strings.Contains(out, "./zn restack R0010") {
		t.Fatalf("expected finish refusal to name ./zn restack R0010, got:\n%s", out)
	}
	f.zn(f.wt, "restack", "R0010")
	if after := f.held(l1Tip, l2); after != before {
		t.Fatalf("restack changed layer 2 commits:\nBEFORE:\n%s\nAFTER:\n%s", before, after)
	}
	f.zn(f.wt, "finish", "c0020")
	if cnt := f.git(f.wt, "rev-list", "--count", l1Tip+"..HEAD"); cnt != "1" {
		t.Fatalf("expected 1 squashed commit after finish, got %s", cnt)
	}
}

func newFixTwoLayers(t *testing.T) *fix {
	t.Helper()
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
	f.git(mainDir, "config", "user.name", "c0300-test")
	f.git(mainDir, "config", "user.email", "c0300-test@example.invalid")

	f.copyTree(filepath.Join(top, "z-nile", "lib"), filepath.Join(mainDir, "z-nile", "lib"))
	f.copyTree(filepath.Join(top, "z-nile", "templates"), filepath.Join(mainDir, "z-nile", "templates"))
	f.writeExec("zn", fmt.Sprintf("#!/bin/sh\nexec '%s' \"$@\"\n", strings.ReplaceAll(zn, "'", "'\\''")))
	f.copyFile(filepath.Join(top, ".gitignore"), filepath.Join(mainDir, ".gitignore"))
	f.write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write(".trackers/next", "issue 50 alpha-bravo-charlie\nraft 20 delta-echo-foxtrot\n")

	raftDoc := fmt.Sprintf("---\nid: R0010\ntype: chore\ntitle: Restack fixture\nslug: restack-fixture\nsingle: false\nissues: [c0010, c0020]\ndesign: ready\ncreated: 2026-11-29\nstatus: %s\n---\n\n# R0010\n\n## Order & dependencies\nc0010\nc0020\n", preparedStamp)
	f.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc)
	f.writeExec(".trackers/z-nile/rafts/R0010/check.sh", fixtureCheckSh)
	for _, spec := range []struct{ id, title string }{
		{"c0010", "alpha"},
		{"c0020", "beta"},
	} {
		issueDoc := fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: %s\nslug: %s\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\ncreated: 2026-11-29\nstatus: %s\n---\n\n# %s\n\n## Problem\nTest problem.\n\n## Solution\nTest solution.\n\n## Design\nTest design.\n\n## Acceptance criteria\n- AC1: not red\n\n## Test plan\n- ok\n", spec.id, spec.title, spec.id, preparedStamp, spec.id)
		f.write(".trackers/z-nile/issues/"+spec.id+"/"+spec.id+".md", issueDoc)
		f.writeExec(".trackers/z-nile/issues/"+spec.id+"/check.sh", fixtureCheckSh)
		f.write(".trackers/z-nile/issues/"+spec.id+"/acceptance/.gitkeep", "")
		f.write(".trackers/z-nile/issues/"+spec.id+"/approval.md", approvalMd(f.t, issueDoc, fixtureCheckSh, "easy"))
	}
	f.writeExec("z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	f.write("z-nile/seed.txt", "seed\n")
	f.git(mainDir, "add", "-A")
	f.git(mainDir, "commit", "-qm", "seed fixture")
	f.git(mainDir, "remote", "add", "origin", origin)
	f.git(mainDir, "push", "-q", "-u", "origin", "main")

	f.git(base, "clone", "-q", origin, other)
	f.git(other, "config", "user.name", "c0300-other")
	f.git(other, "config", "user.email", "c0300-other@example.invalid")

	f.zn(mainDir, "ready", "R0010")
	f.wt = f.zn(mainDir, "worktree", "R0010")
	f.zn(f.wt, "start", "R0010")
	f.writeIn(f.wt, "z-nile/l1.txt", "l1\n")
	f.zn(f.wt, "commit", "-m", "c0010: l1", "--issue", "c0010")
	return f
}

// TestAC5_RestatedRulesMatchContract checks anchor phrases for the commit-preservation rule in the
// CLI usage text, the restack package doc, and zz-rules SKILL.md.
func TestAC5_RestatedRulesMatchContract(t *testing.T) {
	top := znRoot(t)
	checks := []struct {
		path   string
		anchor string
	}{
		{"z-nile/go/cmd/zn/main.go", "keeping every commit; stop at the first conflict, lost commit or red check"},
		{"z-nile/go/internal/cmd/restack/plan.go", "Every commit of a layer is kept, with its subject and change, or the layer is refused unchanged."},
		{"z-nile/skills/zz-rules/SKILL.md", "A restack keeps every commit of each layer, or refuses that layer and leaves it as it was."},
	}
	for _, c := range checks {
		raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(c.path)))
		if err != nil {
			t.Fatalf("read %s: %v", c.path, err)
		}
		if !strings.Contains(string(raw), c.anchor) {
			t.Errorf("%s missing restated rule anchor: %q", c.path, c.anchor)
		}
	}
}
