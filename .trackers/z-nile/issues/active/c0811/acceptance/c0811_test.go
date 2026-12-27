package c0811_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type stubPR struct {
	Number      int    `json:"number"`
	IsDraft     bool   `json:"isDraft"`
	HeadRefName string `json:"headRefName"`
	Title       string `json:"title"`
}

type fixture struct {
	t      *testing.T
	znBin  string
	gitBin string
	base   string
	origin string
	main   string
	wt     string
	binDir string
	ghLog  string
	env    []string
}

func resolveRealGit(cleanSegs []string) string {
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, seg := range cleanSegs {
		cand := filepath.Join(seg, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func newFixture(t *testing.T, githubOrigin bool) *fixture {
	t.Helper()
	znBin := os.Getenv("ZN_TEST_BIN")
	if znBin == "" {
		t.Fatal("ZN_TEST_BIN must be set to the zn binary path")
	}
	if _, err := os.Stat(znBin); err != nil {
		t.Fatalf("cannot find zn binary at %s: %v", znBin, err)
	}
	base := t.TempDir()
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(base, "origin.git")
	if githubOrigin {
		origin = filepath.Join(base, "github.com", "acme", "demo.git")
	}
	if err := os.MkdirAll(filepath.Dir(origin), 0o755); err != nil {
		t.Fatal(err)
	}
	mainDir := filepath.Join(base, "main")
	wtDir := filepath.Join(base, "wt")
	binDir := filepath.Join(base, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ghLog := filepath.Join(base, "gh.log")
	if err := os.WriteFile(ghLog, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cleanSegs := []string{}
	for _, seg := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(seg), "z-nile/bin") || seg == "" {
			continue
		}
		cleanSegs = append(cleanSegs, seg)
	}
	if len(cleanSegs) == 0 {
		cleanSegs = []string{"/usr/bin", "/bin"}
	}
	pathVal := binDir + string(os.PathListSeparator) + strings.Join(cleanSegs, string(os.PathListSeparator))
	env := []string{
		"PATH=" + pathVal,
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
		"ZN_DIRECT=1",
		"ZN_NO_SESSION_LOG=1",
		"PICKMAN_FENCE_SPECS=1",
	}
	f := &fixture{
		t:      t,
		znBin:  znBin,
		gitBin: resolveRealGit(cleanSegs),
		base:   base,
		origin: origin,
		main:   mainDir,
		wt:     wtDir,
		binDir: binDir,
		ghLog:  ghLog,
		env:    env,
	}
	f.mustRun(base, "git", "init", "-q", "--bare", "-b", "main", origin)
	f.mustRun(base, "git", "clone", "-q", origin, mainDir)
	f.mustRun(mainDir, "git", "checkout", "-q", "-B", "main")
	f.write(mainDir, ".gitignore", ".cache/\n.worktree/\n.trackers/*/rafts/active/*/prompt.md\n")
	f.write(mainDir, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write(mainDir, "z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	f.write(mainDir, "z-nile/lib/ac.sh", "check() { shift; \"$@\"; }\nfinish() { :; }\n")
	f.write(mainDir, "z-nile/templates/prompt.md", "# {{RAFT_ID}}\n{{THEME}}\n")
	f.write(mainDir, ".trackers/next", "issue 100 alpha-beta\nraft 100 gamma-delta\n")
	return f
}

func (f *fixture) setGHStub(prs []stubPR, failAll bool) {
	f.t.Helper()
	raw, err := json.Marshal(prs)
	if err != nil {
		f.t.Fatal(err)
	}
	prJSON := filepath.Join(f.base, "prs.json")
	if err := os.WriteFile(prJSON, raw, 0o644); err != nil {
		f.t.Fatal(err)
	}
	failBlock := ""
	if failAll {
		failBlock = "echo 'gh: offline or unauthenticated' >&2\nexit 1\n"
	}
	script := "#!/usr/bin/env bash\n" +
		"printf '%s\\n' \"$*\" >> " + shellQuote(f.ghLog) + "\n" +
		failBlock +
		"case \"$1 $2\" in\n" +
		"  \"pr list\")\n" +
		"    if [[ \"$*\" == *\"isDraft\"* ]]; then\n" +
		"      cat " + shellQuote(prJSON) + "\n" +
		"      printf '\\n'\n" +
		"    else\n" +
		"      printf '[]\\n'\n" +
		"    fi\n" +
		"    exit 0 ;;\n" +
		"  \"api graphql\")\n" +
		"    printf '%s\\n' '{\"data\":{\"repository\":{}}}'\n" +
		"    exit 0 ;;\n" +
		"  \"pr close\"|\"pr edit\"|\"pr create\")\n" +
		"    exit 0 ;;\n" +
		"esac\n" +
		"exit 0\n"
	ghPath := filepath.Join(f.binDir, "gh")
	if err := os.WriteFile(ghPath, []byte(script), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) clearGHLog() {
	f.t.Helper()
	if err := os.WriteFile(f.ghLog, nil, 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) ghCalls() []string {
	f.t.Helper()
	raw, err := os.ReadFile(f.ghLog)
	if err != nil {
		f.t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func (f *fixture) write(root, rel, content string) {
	f.t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) run(dir, name string, args ...string) (string, string, int) {
	f.t.Helper()
	if name == "git" {
		name = f.gitBin
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = f.env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err == nil {
		return outBuf.String(), errBuf.String(), 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return outBuf.String(), errBuf.String(), ee.ExitCode()
	}
	f.t.Fatalf("exec %s %v: %v", name, args, err)
	return "", "", -1
}

func (f *fixture) mustRun(dir, name string, args ...string) string {
	f.t.Helper()
	out, errOut, code := f.run(dir, name, args...)
	if code != 0 {
		f.t.Fatalf("%s %v failed (%d):\nstdout:\n%s\nstderr:\n%s", name, args, code, out, errOut)
	}
	return out
}

func (f *fixture) commitAll(dir, msg string) {
	f.t.Helper()
	f.mustRun(dir, "git", "add", "-A")
	f.mustRun(dir, "git", "commit", "-q", "-m", msg)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func closedPRNumbers(calls []string) (closed []string, sawDeleteBranch bool, missingComment []string) {
	for _, c := range calls {
		if !strings.HasPrefix(c, "pr close ") {
			continue
		}
		fields := strings.Fields(c)
		if len(fields) < 3 {
			continue
		}
		num := fields[2]
		closed = append(closed, num)
		if slices.Contains(fields, "--delete-branch") || slices.Contains(fields, "-d") {
			sawDeleteBranch = true
		}
		if !slices.Contains(fields, "--comment") && !slices.Contains(fields, "-c") {
			missingComment = append(missingComment, num)
		}
	}
	slices.Sort(closed)
	return closed, sawDeleteBranch, missingComment
}

const okCheck = "#!/usr/bin/env bash\n" +
	"HERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
	"source \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\n" +
	"check \"AC1: ok\" true\n" +
	"finish\n"

func issueDoc(id, title, raft, risk, status string) string {
	return "---\n" +
		"id: " + id + "\n" +
		"type: chore\n" +
		"title: " + title + "\n" +
		"slug: slug-" + id + "\n" +
		"raft: " + raft + "\n" +
		"depends_on: []\n" +
		"risk: " + risk + "\n" +
		"approval: auto\n" +
		"emergent: false\n" +
		"design: ready\n" +
		"created: 2026-12-27\n" +
		"idea: challenged\n" +
		"status: " + status + "\n" +
		"---\n\n" +
		"# " + id + ": " + title + "\n\n" +
		"## Problem\nSomething.\n\n" +
		"## Solution\nFix it.\n\n" +
		"## Acceptance criteria\n- AC1: ok\n"
}

func raftDoc(id, slug, issues, status string) string {
	return "---\n" +
		"id: " + id + "\n" +
		"type: chore\n" +
		"title: " + slug + "\n" +
		"slug: " + slug + "\n" +
		"single: false\n" +
		"layers: reviewed\n" +
		"issues: [" + issues + "]\n" +
		"design: ready\n" +
		"created: 2026-12-27\n" +
		"status: " + status + "\n" +
		"---\n\n" +
		"# " + id + "\n\n" +
		"## Theme\nTheme for " + id + ".\n\n" +
		"## Order & dependencies\n" + strings.ReplaceAll(issues, ", ", "\n") + "\n"
}

func fillTrace(skel, raftDir, issueDir string, srcPath string) string {
	var claimIDs []string
	var out []string
	section := ""
	for _, line := range strings.Split(skel, "\n") {
		switch {
		case strings.HasPrefix(line, "## Claims"):
			section = "claims"
			out = append(out, line)
		case strings.HasPrefix(line, "## Source files"):
			section = "sources"
			out = append(out, line)
		case strings.HasPrefix(line, "##"):
			section = ""
			out = append(out, line)
		case section == "claims" && strings.HasPrefix(line, "|"):
			parts := strings.Split(line, "|")
			if len(parts) >= 5 {
				raw := strings.TrimSpace(parts[1])
				if strings.Contains(raw, ":") && !strings.HasPrefix(raw, "---") {
					cid := strings.Fields(raw)[0]
					claimIDs = append(claimIDs, cid)
					docRef := raftDir + "/R0010.md:1"
					testRef := raftDir + "/check.sh:4"
					if strings.HasPrefix(cid, "c0010:") {
						docRef = issueDir + "/c0010.md:1"
						testRef = issueDir + "/check.sh:4"
					}
					out = append(out, "| "+raw+" | "+docRef+" | "+testRef+" | "+srcPath+":1 |")
					continue
				}
			}
			out = append(out, line)
		case section == "sources" && strings.HasPrefix(line, "|"):
			parts := strings.Split(line, "|")
			if len(parts) >= 3 {
				file := strings.TrimSpace(parts[1])
				if file != "" && file != "file" && !strings.HasPrefix(file, "---") {
					out = append(out, "| "+file+" | "+strings.Join(claimIDs, ", ")+" |")
					continue
				}
			}
			out = append(out, line)
		default:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func TestAC1_DoneClosesDraftPRs(t *testing.T) {
	t.Parallel()
	runCase := func(t *testing.T, failGH bool) (int, string, string, []string) {
		t.Helper()
		f := newFixture(t, true)
		f.write(f.main, ".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "land-raft", "c0010", "prepared-amber-otter-lynx"))
		f.write(f.main, ".trackers/z-nile/rafts/R0010/check.sh", okCheck)
		f.write(f.main, ".trackers/z-nile/issues/c0010/c0010.md", issueDoc("c0010", "One", "R0010", "normal", "prepared-amber-otter-lynx"))
		f.write(f.main, ".trackers/z-nile/issues/c0010/check.sh", okCheck)
		// Second still-active unrelated raft R0020.
		f.write(f.main, ".trackers/z-nile/rafts/active/R0020/R0020.md", raftDoc("R0020", "other-active", "c0020", "active-amber-otter-lynx"))
		f.write(f.main, ".trackers/z-nile/rafts/active/R0020/check.sh", okCheck)
		f.write(f.main, ".trackers/z-nile/issues/active/c0020/c0020.md", issueDoc("c0020", "Two", "R0020", "normal", "active-amber-otter-lynx"))
		f.write(f.main, ".trackers/z-nile/issues/active/c0020/check.sh", okCheck)
		f.commitAll(f.main, "seed")
		f.mustRun(f.main, "git", "push", "-q", "-u", "origin", "main")

		f.setGHStub([]stubPR{
			{Number: 101, IsDraft: true, HeadRefName: "R0010/1/c0010", Title: "R0010: one"},
			{Number: 102, IsDraft: true, HeadRefName: "R0005/1/c0010", Title: "Old R0005 c0010"},
			{Number: 103, IsDraft: true, HeadRefName: "R0020/1/c0010", Title: "Unrelated active R0020"},
			{Number: 104, IsDraft: false, HeadRefName: "R0010/1/c0010", Title: "Human PR"},
			{Number: 105, IsDraft: true, HeadRefName: "feat/unrelated", Title: "Unrelated"},
		}, false)

		f.mustRun(f.main, f.znBin, "ready", "R0010")
		wt := strings.TrimSpace(f.mustRun(f.main, f.znBin, "worktree", "R0010"))
		f.mustRun(wt, f.znBin, "start", "R0010")
		f.write(wt, "z-nile/one.txt", "1\n")
		f.commitAll(wt, "c0010 change")
		f.mustRun(wt, f.znBin, "finish", "c0010")
		skel := f.mustRun(wt, f.znBin, "trace", "R0010")
		raftDir := ".trackers/z-nile/rafts/active/R0010"
		issueDir := ".trackers/z-nile/issues/active/c0010"
		f.write(wt, raftDir+"/trace-001.md", fillTrace(skel, raftDir, issueDir, "z-nile/one.txt"))
		f.write(wt, raftDir+"/final-review-001.md", "# Final review 001\n\nVerdict: approve\n")
		f.commitAll(wt, "R0010: final review and trace")
		f.mustRun(wt, "git", "push", "-q", "origin", "R0010/1/c0010")

		if failGH {
			f.setGHStub(nil, true)
		}
		f.clearGHLog()
		out, errOut, code := f.run(wt, f.znBin, "done", "R0010", "--direct")
		return code, out, errOut, f.ghCalls()
	}

	t.Run("closes landed and superseded draft PRs only", func(t *testing.T) {
		t.Parallel()
		code, out, errOut, calls := runCase(t, false)
		if code != 0 || !strings.Contains(out, "landed R0010") {
			t.Fatalf("zn done failed: code=%d out=%q err=%q", code, out, errOut)
		}
		closed, sawDelete, missingComment := closedPRNumbers(calls)
		want := []string{"101", "102"}
		if !slices.Equal(closed, want) {
			t.Fatalf("closed PRs = %v, want %v; all gh calls:\n%s", closed, want, strings.Join(calls, "\n"))
		}
		if sawDelete {
			t.Fatalf("gh pr close must not delete branches; calls:\n%s", strings.Join(calls, "\n"))
		}
		if len(missingComment) > 0 {
			t.Fatalf("gh pr close missing --comment for PRs %v; calls:\n%s", missingComment, strings.Join(calls, "\n"))
		}
	})

	t.Run("gh failure warns without failing or rolling back", func(t *testing.T) {
		t.Parallel()
		code, out, errOut, _ := runCase(t, true)
		if code != 0 || !strings.Contains(out, "landed R0010") {
			t.Fatalf("zn done must succeed when gh fails: code=%d out=%q err=%q", code, out, errOut)
		}
		if !strings.Contains(strings.ToLower(errOut), "warning:") {
			t.Fatalf("expected warning on stderr when gh fails, got %q", errOut)
		}
	})
}

func TestAC2_CloseClosesDraftPRs(t *testing.T) {
	t.Parallel()
	f := newFixture(t, true)
	f.write(f.main, ".trackers/z-nile/issues/c0010/c0010.md", issueDoc("c0010", "To close", "", "normal", "new-amber-otter-lynx"))
	f.write(f.main, ".trackers/z-nile/issues/c0011/c0011.md", issueDoc("c0011", "Offline close", "", "normal", "new-amber-otter-lynx"))
	f.write(f.main, ".trackers/z-nile/issues/c0012/c0012.md", issueDoc("c0012", "Open sibling", "R0030", "normal", "prepared-amber-otter-lynx"))
	f.write(f.main, ".trackers/z-nile/rafts/R0030/R0030.md", raftDoc("R0030", "shared-raft", "c0012", "prepared-amber-otter-lynx"))
	f.commitAll(f.main, "seed")
	f.mustRun(f.main, "git", "push", "-q", "-u", "origin", "main")
	f.mustRun(f.main, "git", "worktree", "add", "-q", "-b", "work", f.wt, "origin/main")

	f.setGHStub([]stubPR{
		{Number: 201, IsDraft: true, HeadRefName: "R0009/1/c0010", Title: "Old raft layer"},
		{Number: 202, IsDraft: true, HeadRefName: "R0030/1/c0010", Title: "Shared raft layer"},
		{Number: 203, IsDraft: true, HeadRefName: "prep-c0010", Title: "Prep work"},
		{Number: 204, IsDraft: true, HeadRefName: "docs/cleanup", Title: "Fix c0010 later"},
		{Number: 205, IsDraft: false, HeadRefName: "c0010-human", Title: "c0010 human PR"},
		{Number: 206, IsDraft: true, HeadRefName: "prep-c00100", Title: "Follow up c00100"},
	}, false)

	// --carry must make zero gh calls.
	f.clearGHLog()
	f.mustRun(f.wt, f.znBin, "close", "c0011", "--reason", "local only", "--carry")
	if calls := f.ghCalls(); len(calls) != 0 {
		t.Fatalf("zn close --carry must not call gh, got:\n%s", strings.Join(calls, "\n"))
	}
	f.mustRun(f.wt, "git", "checkout", "--", ".trackers/z-nile/issues/c0011/c0011.md")

	// Published close closes matching draft PRs except rafts with remaining open members and non-drafts.
	f.clearGHLog()
	out, errOut, code := f.run(f.wt, f.znBin, "close", "c0010", "--reason", "superseded")
	if code != 0 || !strings.Contains(out, "closed c0010 on origin/main") {
		t.Fatalf("zn close failed: code=%d out=%q err=%q", code, out, errOut)
	}
	calls := f.ghCalls()
	closed, sawDelete, missingComment := closedPRNumbers(calls)
	want := []string{"201", "203", "204"}
	if !slices.Equal(closed, want) {
		t.Fatalf("closed PRs = %v, want %v; all gh calls:\n%s", closed, want, strings.Join(calls, "\n"))
	}
	if sawDelete {
		t.Fatalf("gh pr close must not delete branches; calls:\n%s", strings.Join(calls, "\n"))
	}
	if len(missingComment) > 0 {
		t.Fatalf("gh pr close missing --comment for PRs %v; calls:\n%s", missingComment, strings.Join(calls, "\n"))
	}

	// Offline/unauthenticated gh warns without failing close.
	f.setGHStub(nil, true)
	f.clearGHLog()
	out, errOut, code = f.run(f.wt, f.znBin, "close", "c0011", "--reason", "offline test")
	if code != 0 || !strings.Contains(out, "closed c0011 on origin/main") {
		t.Fatalf("zn close must succeed when gh fails: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(strings.ToLower(errOut), "warning:") {
		t.Fatalf("expected warning on stderr when gh fails, got %q", errOut)
	}
}

func TestAC3_StopLeavesDraftPRsOpen(t *testing.T) {
	t.Parallel()
	f := newFixture(t, true)
	f.write(f.main, ".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "stop-raft", "c0010", "prepared-amber-otter-lynx"))
	f.write(f.main, ".trackers/z-nile/rafts/R0010/check.sh", okCheck)
	f.write(f.main, ".trackers/z-nile/issues/c0010/c0010.md", issueDoc("c0010", "One", "R0010", "normal", "prepared-amber-otter-lynx"))
	f.write(f.main, ".trackers/z-nile/issues/c0010/check.sh", okCheck)
	f.commitAll(f.main, "seed")
	f.mustRun(f.main, "git", "push", "-q", "-u", "origin", "main")
	f.setGHStub([]stubPR{
		{Number: 301, IsDraft: true, HeadRefName: "R0010/1/c0010", Title: "R0010: one"},
	}, false)
	f.mustRun(f.main, f.znBin, "ready", "R0010")
	f.clearGHLog()
	f.mustRun(f.main, f.znBin, "stop", "R0010")
	closed, _, _ := closedPRNumbers(f.ghCalls())
	if len(closed) != 0 {
		t.Fatalf("zn stop must not close draft PRs, closed=%v; calls:\n%s", closed, strings.Join(f.ghCalls(), "\n"))
	}
}
