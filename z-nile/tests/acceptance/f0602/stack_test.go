package f0602_acceptance_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	preparedStamp = "prepared-quiet-copper-falcon"
	trackerRoot   = ".trackers/pickman"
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
		bin := filepath.Join(dir, "f0602-zn")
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
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true, "ZN_STAGE_DIR": true, "ZN_CLI": true,
		"ZN_STAGE_ROOT": true, "ZN_APPROVE_SESSION": true, "ZN_TOP": true, "ZN_VIA": true,
		"ZN_CWD": true, "ZN_ACTOR": true, "ZN_REAL_GIT": true, "ZN_REAL_GH": true,
		"CLAUDECODE": true, "AI_AGENT": true,
		"CLAUDE_CODE_SESSION_ID": true, "CURSOR_AGENT": true, "GROK_SESSION_ID": true,
		"KIMI_SESSION_ID": true, "KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
	}
	out := make([]string, 0, len(os.Environ())+10)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] && k != "PATH" && k != "HOME" {
			out = append(out, kv)
		}
	}
	out = append(out,
		"PATH="+path,
		"HOME="+home,
		"ZN_LIVE=off",
		"ZN_TRAIN=off",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"ZN_SPEC_CACHE=off",
		"PICKMAN_PUBLISH=1",
		"GIT_OPTIONAL_LOCKS=0",
		"ZN_MEASURED=1",
	)
	return out
}

// runOverlayProbe runs a Go test snippet virtually mounted inside z-nile/go/cmd/zn via -overlay,
// so it can exercise internal/* packages (including StdinIsTTY: true) without touching the real repository.
func runOverlayProbe(t *testing.T, extraEnv []string, source string) (int, string) {
	t.Helper()
	goRoot := filepath.Join(znRoot(t), "z-nile", "go")
	dir := t.TempDir()
	srcFile := filepath.Join(dir, "f0602_probe_test.go")
	if err := os.WriteFile(srcFile, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	virtual := filepath.Join(goRoot, "cmd", "zn", "f0602_probe_test.go")
	overlayBytes, _ := json.Marshal(map[string]map[string]string{
		"Replace": {virtual: srcFile},
	})
	overlayFile := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlayFile, overlayBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-vet=off", "-count=1", "-v", "-run", "^TestF0602Probe$", "-overlay", overlayFile, "./cmd/zn")
	cmd.Dir = goRoot
	env := cleanEnv("", dir)
	env = append(env, extraEnv...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec go test -overlay: %v", err)
		}
	}
	return code, string(out)
}

type fixture struct {
	t      *testing.T
	base   string
	origin string
	main   string
	bin    string
	ghBin  string
	env    []string
}

func newFixture(t *testing.T, files map[string]string) *fixture {
	t.Helper()
	root := znRoot(t)
	base := t.TempDir()
	origin := filepath.Join(base, "origin-github.com.git")
	main := filepath.Join(base, "main")
	ghBin := filepath.Join(base, "ghbin")
	if err := os.MkdirAll(ghBin, 0o755); err != nil {
		t.Fatal(err)
	}
	ghScript := "#!/bin/sh\ncase \"$1 $2\" in\n  \"pr list\") exit 0 ;;\n  \"pr create\") echo \"https://github.com/x/y/pull/1\"; exit 0 ;;\n  \"pr view\") echo main; exit 0 ;;\n  \"pr edit\") exit 0 ;;\nesac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(ghBin, "gh"), []byte(ghScript), 0o755); err != nil {
		t.Fatal(err)
	}
	luneScript := `#!/bin/sh
if [ -n "$PICKMAN_RESULTS" ]; then
  while [ "$#" -gt 0 ] && [ "$1" != "--" ]; do shift; done
  [ "$1" = "--" ] && shift
  printf '{"files":[' > "$PICKMAN_RESULTS"
  sep=""
  for f in "$@"; do
    printf '%s{"file":"%s","loaded":true,"cases":[{"name":"ok","ok":true}]}' "$sep" "$f" >> "$PICKMAN_RESULTS"
    sep=","
  done
  printf ']}\n' >> "$PICKMAN_RESULTS"
fi
exit 0
`
	if err := os.WriteFile(filepath.Join(ghBin, "lune"), []byte(luneScript), 0o755); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}

	f := &fixture{
		t:      t,
		base:   base,
		origin: origin,
		main:   main,
		bin:    znBinary(t),
		ghBin:  ghBin,
		env:    cleanEnv(ghBin, home),
	}
	f.git(base, "init", "-q", "--bare", "-b", "main", origin)
	f.git(base, "clone", "-q", origin, main)
	f.git(main, "config", "user.name", "Stack Tester")
	f.git(main, "config", "user.email", "stack@example.invalid")

	projTOML := "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
	tribTOML := "[[tributary]]\nname = \"pipeline\"\npurpose = \"pipeline tests\"\n\n[[tributary]]\nname = \"gate\"\npurpose = \"gate tests\"\n"
	acStub := "#!/usr/bin/env bash\nZN_ROOT=\"$(git rev-parse --show-toplevel)\"\nmkdir -p \"$ZN_ROOT/pickman\"\ncd \"$ZN_ROOT/pickman\" || exit 1\n_ok=0; _bad=0\ncheck() { local lbl=\"$1\"; shift; if \"$@\"; then echo \"PASS  $lbl\"; _ok=$((_ok+1)); else echo \"FAIL  $lbl\"; _bad=$((_bad+1)); fi; }\nfinish() { echo \"---- $_ok/$((_ok+_bad)) criteria passed\"; [ \"$_bad\" -eq 0 ]; }\n"
	writeFile(t, main, "z-nile/projects.toml", projTOML)
	writeFile(t, main, "z-nile/lib/ac.sh", acStub)
	writeFile(t, main, "z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	writeFile(t, main, "z-nile/tests/.keep", "")
	writeFile(t, main, "zn", fmt.Sprintf("#!/usr/bin/env bash\nexec %q \"$@\"\n", f.bin))
	if err := os.Chmod(filepath.Join(main, "zn"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, main, "pickman/src/.keep", "")
	writeFile(t, main, trackerRoot+"/tributaries.toml", tribTOML)
	writeFile(t, main, ".trackers/next", "issue 100 alpha-beta-gamma\nraft 100 delta-echo-foxtrot\n")
	if gi, err := os.ReadFile(filepath.Join(root, ".gitignore")); err == nil {
		writeFile(t, main, ".gitignore", string(gi))
	}
	for _, rel := range []string{
		"z-nile/lib/fence.sh",
		"z-nile/templates/prompt.md",
		"z-nile/templates/raft/check.sh",
		"z-nile/templates/raft/doc.md",
	} {
		if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			writeFile(t, main, rel, string(data))
		}
	}
	for rel, content := range files {
		writeFile(t, main, rel, content)
	}
	f.git(main, "add", "-A")
	f.git(main, "commit", "-qm", "seed fixture")
	f.git(main, "push", "-q", "-u", "origin", "main")
	return f
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	mode := os.FileMode(0o644)
	if strings.HasSuffix(rel, ".sh") {
		mode = 0o755
	}
	if err := os.WriteFile(full, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command(gitBin(), args...)
	cmd.Dir = dir
	cmd.Env = f.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) gitTry(dir string, args ...string) (string, error) {
	cmd := exec.Command(gitBin(), args...)
	cmd.Dir = dir
	cmd.Env = f.env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (f *fixture) zn(dir string, extraEnv []string, args ...string) (int, string, string) {
	f.t.Helper()
	cmd := exec.Command(f.bin, args...)
	cmd.Dir = dir
	env := append([]string(nil), f.env...)
	env = append(env, extraEnv...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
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

func (f *fixture) mustZN(dir string, args ...string) string {
	f.t.Helper()
	code, out, errOut := f.zn(dir, nil, args...)
	if code != 0 {
		f.t.Fatalf("zn %v failed (%d):\nstdout:\n%s\nstderr:\n%s", args, code, out, errOut)
	}
	return out
}

func checkSH(body string) string {
	return "#!/usr/bin/env bash\n" +
		"HERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
		"source \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\n" +
		body + "\nfinish\n"
}

func issueDoc(id, raft, trib, deps string) string {
	tribLine := ""
	if trib != "" {
		tribLine = "tributary: " + trib + "\n"
	}
	return fmt.Sprintf(`---
id: %s
type: chore
title: %s title
slug: %s
raft: %s
depends_on: [%s]
%srisk: easy
emergent: false
design: ready
created: 2026-12-19
status: %s
---

# %s: %s title

## Problem
- %s problem.

## Solution
- %s solution.

## Design
### Short note
Problem: %s problem.
Change: %s change.
Files: `+"`src/%s.luau`"+`
Test: `+"`tests/unit/%s.spec.luau`"+`
Risk: low.

## Acceptance criteria
- AC1: %s works.
`, id, id, id, raft, deps, tribLine, preparedStamp, id, id, id, id, id, id, id, id, id)
}

func raftDoc(id, issues, trib string) string {
	tribLine := ""
	if trib != "" {
		tribLine = "tributary: " + trib + "\n"
	}
	return fmt.Sprintf(`---
id: %s
type: chore
title: %s raft
slug: %s
single: false
issues: [%s]
%srisk: easy
design: ready
created: 2026-12-19
status: %s
---

# %s: %s raft

## Order & dependencies
%s
`, id, id, id, issues, tribLine, preparedStamp, id, id, strings.ReplaceAll(issues, ", ", "\n"))
}

func seedThreeRafts(t *testing.T, checkB string, extra map[string]string) *fixture {
	t.Helper()
	okCheck := checkSH(`check "AC1: ok" true`)
	if checkB == "" {
		checkB = okCheck
	}
	files := map[string]string{
		trackerRoot + "/architecture.md":       "# arch\n",
		trackerRoot + "/rafts/R0010/R0010.md":  raftDoc("R0010", "c0010", "pipeline"),
		trackerRoot + "/rafts/R0010/check.sh":  okCheck,
		trackerRoot + "/rafts/R0020/R0020.md":  raftDoc("R0020", "c0020", "pipeline"),
		trackerRoot + "/rafts/R0020/check.sh":  checkB,
		trackerRoot + "/rafts/R0030/R0030.md":  raftDoc("R0030", "c0030", "pipeline"),
		trackerRoot + "/rafts/R0030/check.sh":  okCheck,
		trackerRoot + "/rafts/R0040/R0040.md":  raftDoc("R0040", "c0040", "gate"),
		trackerRoot + "/rafts/R0040/check.sh":  okCheck,
		trackerRoot + "/rafts/R0050/R0050.md":  raftDoc("R0050", "c0050", "pipeline"),
		trackerRoot + "/rafts/R0050/check.sh":  okCheck,
		trackerRoot + "/issues/c0010/c0010.md": issueDoc("c0010", "R0010", "pipeline", ""),
		trackerRoot + "/issues/c0010/check.sh": okCheck,
		trackerRoot + "/issues/c0020/c0020.md": issueDoc("c0020", "R0020", "pipeline", ""),
		trackerRoot + "/issues/c0020/check.sh": checkB,
		trackerRoot + "/issues/c0030/c0030.md": issueDoc("c0030", "R0030", "pipeline", ""),
		trackerRoot + "/issues/c0030/check.sh": okCheck,
		trackerRoot + "/issues/c0040/c0040.md": issueDoc("c0040", "R0040", "gate", ""),
		trackerRoot + "/issues/c0040/check.sh": okCheck,
		trackerRoot + "/issues/c0050/c0050.md": issueDoc("c0050", "R0050", "pipeline", ""),
		trackerRoot + "/issues/c0050/check.sh": okCheck,
	}
	for k, v := range extra {
		files[k] = v
	}
	return newFixture(t, files)
}

func (f *fixture) buildFinishedLayer(raftID, issueID, fileName, content string) string {
	f.t.Helper()
	wt := strings.TrimSpace(f.mustZN(f.main, "worktree", raftID))
	f.mustZN(wt, "start", raftID)
	writeFile(f.t, wt, fileName, content)
	writeFile(f.t, wt, trackerRoot+"/rafts/active/"+raftID+"/final-review-001.md", "# Final Review 001\n\nVerdict: approve\n")
	f.git(wt, "add", "-A")
	f.git(wt, "commit", "-qm", issueID+": work")
	f.git(wt, "push", "-q", "origin", "HEAD")
	f.mustZN(wt, "finish", issueID)
	return wt
}

func (f *fixture) writeTrace(wt, raftID string) {
	f.t.Helper()
	skel := f.mustZN(wt, "trace", raftID)
	commit := ""
	var claims []string
	var sources []string
	section := ""
	for _, line := range strings.Split(skel, "\n") {
		tr := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(tr, "Commit: "):
			commit = strings.TrimSpace(strings.TrimPrefix(tr, "Commit: "))
		case tr == "## Claims":
			section = "claims"
		case tr == "## Source files":
			section = "sources"
		case section == "claims" && strings.HasPrefix(tr, "| ") && !strings.HasPrefix(tr, "| claim ") && !strings.HasPrefix(tr, "|---"):
			parts := strings.Split(tr, "|")
			if len(parts) >= 2 {
				claims = append(claims, strings.TrimSpace(parts[1]))
			}
		case section == "sources" && strings.HasPrefix(tr, "| ") && !strings.HasPrefix(tr, "| file ") && !strings.HasPrefix(tr, "|---"):
			parts := strings.Split(tr, "|")
			if len(parts) >= 2 {
				sources = append(sources, strings.TrimSpace(parts[1]))
			}
		}
	}
	raftDir := strings.TrimSpace(f.mustZN(wt, "find", raftID))
	codeRef := "none"
	if len(sources) > 0 {
		codeRef = sources[0] + ":1"
	}
	firstClaim := ""
	if len(claims) > 0 {
		firstClaim = strings.SplitN(claims[0], ":", 3)[0] + ":" + strings.SplitN(claims[0], ":", 3)[1]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Trace: %s\n\nCommit: %s\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n", raftID, commit)
	checkLine := map[string]int{}
	issueDir := map[string]string{}
	for _, raw := range claims {
		id := strings.SplitN(raw, ":", 2)[0]
		if issueDir[id] == "" {
			d := strings.TrimSpace(f.mustZN(wt, "find", id))
			issueDir[id] = d
			ln := 1
			if chk, err := os.ReadFile(filepath.Join(wt, filepath.FromSlash(d+"/check.sh"))); err == nil {
				for i, l := range strings.Split(string(chk), "\n") {
					if strings.HasPrefix(strings.TrimSpace(l), "check ") {
						ln = i + 1
						break
					}
				}
			}
			checkLine[id] = ln
		}
		fmt.Fprintf(&b, "| %s | %s/%s.md:1 | %s/check.sh:%d | %s |\n", raw, issueDir[id], id, issueDir[id], checkLine[id], codeRef)
	}
	b.WriteString("\n## Source files\n\n| file | claims |\n|---|---|\n")
	for _, s := range sources {
		fmt.Fprintf(&b, "| %s | %s |\n", s, firstClaim)
	}
	writeFile(f.t, wt, raftDir+"/trace.md", b.String())
	revPath := filepath.Join(wt, filepath.FromSlash(raftDir+"/final-review-001.md"))
	if _, err := os.Stat(revPath); err != nil {
		writeFile(f.t, wt, raftDir+"/final-review-001.md", "# Final Review 001\n\nVerdict: approve\n")
	}
	f.git(wt, "add", raftDir+"/trace.md", raftDir+"/final-review-001.md")
	f.git(wt, "commit", "-qm", raftID+": trace")
	f.git(wt, "push", "-q", "origin", "HEAD")
}

// buildWaitingRaft finishes a raft, seals its trace.md, and (for non-stacked bases) runs `done --stage`
// so `ForRaft` reaches Action=="wait" (waiting solely on owner approval).
func (f *fixture) buildWaitingRaft(raftID, issueID, fileName, content string, stageBase bool) string {
	f.t.Helper()
	wt := f.buildFinishedLayer(raftID, issueID, fileName, content)
	f.writeTrace(wt, raftID)
	if stageBase {
		f.mustZN(wt, "done", raftID, "--stage")
	}
	return wt
}

func (f *fixture) approveInProcess(dir, issueID string) {
	f.t.Helper()
	probe := fmt.Sprintf(`package main_test
import (
	"bytes"
	"context"
	"os"
	"testing"
	"znile/internal/cmd/approve"
	"znile/internal/cmd/guardutil"
)
func TestF0602Probe(t *testing.T) {
	var out, errBuf bytes.Buffer
	env := guardutil.Env{
		RepoRoot: os.Getenv("PROBE_DIR"),
		Environ: os.Environ(),
		Stdout: &out,
		Stderr: &errBuf,
		StdinIsTTY: func() bool { return true },
	}
	if code := approve.Run(context.Background(), env, []string{%q}); code != 0 {
		t.Fatalf("approve %s failed (%%d): %%s %%s", code, out.String(), errBuf.String())
	}
}
`, issueID, issueID)
	if code, out := runOverlayProbe(f.t, []string{"PROBE_DIR=" + dir, "PATH=" + f.ghBin + string(os.PathListSeparator) + stripWrapperBin(os.Getenv("PATH"))}, probe); code != 0 {
		f.t.Fatalf("in-process approve %s failed (%d):\n%s", issueID, code, out)
	}
}

func (f *fixture) reworkInProcess(dir, issueID, stage, note string) {
	f.t.Helper()
	probe := fmt.Sprintf(`package main_test
import (
	"bytes"
	"context"
	"os"
	"testing"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/rework"
)
func TestF0602Probe(t *testing.T) {
	var out, errBuf bytes.Buffer
	env := guardutil.Env{
		RepoRoot: os.Getenv("PROBE_DIR"),
		Environ: os.Environ(),
		Stdout: &out,
		Stderr: &errBuf,
		StdinIsTTY: func() bool { return true },
	}
	if code := rework.Run(context.Background(), env, []string{%q, "--stage", %q, "--note", %q}); code != 0 {
		t.Fatalf("rework %s --stage %s failed (%%d): %%s %%s", code, out.String(), errBuf.String())
	}
}
`, issueID, stage, note, issueID, stage)
	if code, out := runOverlayProbe(f.t, []string{"PROBE_DIR=" + dir, "PATH=" + f.ghBin + string(os.PathListSeparator) + stripWrapperBin(os.Getenv("PATH"))}, probe); code != 0 {
		f.t.Fatalf("in-process rework %s --stage %s failed (%d):\n%s", issueID, stage, code, out)
	}
}

func (f *fixture) writeStackHoldRef(dir, raftID, rootRaft, cause, detail string) {
	f.t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	rec := map[string]any{
		"version":    1,
		"raft":       raftID,
		"root_raft":  rootRaft,
		"cause":      cause,
		"detail":     detail,
		"created_at": now,
		"updated_at": now,
		"actor":      "human:test",
	}
	raw, _ := json.Marshal(rec)
	blobCmd := exec.Command(gitBin(), "hash-object", "-w", "--stdin")
	blobCmd.Dir = dir
	blobCmd.Env = f.env
	blobCmd.Stdin = bytes.NewReader(raw)
	blobOut, err := blobCmd.Output()
	if err != nil {
		f.t.Fatalf("hash-object hold: %v", err)
	}
	blob := strings.TrimSpace(string(blobOut))
	treeCmd := exec.Command(gitBin(), "mktree")
	treeCmd.Dir = dir
	treeCmd.Env = f.env
	treeCmd.Stdin = strings.NewReader(fmt.Sprintf("100644 blob %s\t%s.json\n", blob, raftID))
	subOut, err := treeCmd.Output()
	if err != nil {
		f.t.Fatalf("mktree rafts: %v", err)
	}
	rootTreeCmd := exec.Command(gitBin(), "mktree")
	rootTreeCmd.Dir = dir
	rootTreeCmd.Env = f.env
	rootTreeCmd.Stdin = strings.NewReader(fmt.Sprintf("040000 tree %s\trafts\n", strings.TrimSpace(string(subOut))))
	rootTreeOut, err := rootTreeCmd.Output()
	if err != nil {
		f.t.Fatalf("mktree root: %v", err)
	}
	commitSHA := f.git(dir, "commit-tree", strings.TrimSpace(string(rootTreeOut)), "-m", "statebus: seed stack-hold "+raftID)
	f.git(dir, "update-ref", "refs/zn/state/stack-hold", commitSHA)
	f.git(dir, "push", "-q", "--force", "origin", "refs/zn/state/stack-hold:refs/zn/state/stack-hold")
}

func (f *fixture) deleteHoldEverywhere(extraDir string) {
	f.t.Helper()
	for _, dir := range []string{f.origin, f.main, extraDir} {
		if dir == "" {
			continue
		}
		_, _ = f.gitTry(dir, "update-ref", "-d", "refs/zn/state/stack-hold")
		_, _ = f.gitTry(dir, "update-ref", "-d", "refs/zn/remote/origin/state/stack-hold")
	}
}

func TestAC1_OptimisticTributaryStackingAndGuards(t *testing.T) {
	t.Parallel()
	okCheck := checkSH(`check "AC1: ok" true`)
	extra := map[string]string{
		trackerRoot + "/issues/c0060/c0060.md": issueDoc("c0060", "", "pipeline", ""),
		trackerRoot + "/issues/c0060/check.sh": okCheck,
		trackerRoot + "/issues/c0070/c0070.md": issueDoc("c0070", "R0070", "", ""),
		trackerRoot + "/issues/c0070/check.sh": okCheck,
		trackerRoot + "/rafts/R0070/R0070.md":  raftDoc("R0070", "c0070", ""),
		trackerRoot + "/rafts/R0070/check.sh":  okCheck,
		trackerRoot + "/issues/c0080/c0080.md": issueDoc("c0080", "R0080", "pipeline", "c0099"),
		trackerRoot + "/issues/c0080/check.sh": okCheck,
		trackerRoot + "/rafts/R0080/R0080.md":  raftDoc("R0080", "c0080", "pipeline"),
		trackerRoot + "/rafts/R0080/check.sh":  okCheck,
		trackerRoot + "/issues/c0090/c0090.md": issueDoc("c0090", "R0090", "pipeline", "c0010"),
		trackerRoot + "/issues/c0090/check.sh": okCheck,
		trackerRoot + "/rafts/R0090/R0090.md":  raftDoc("R0090", "c0090", "pipeline"),
		trackerRoot + "/rafts/R0090/check.sh":  okCheck,
		trackerRoot + "/issues/c0099/c0099.md": issueDoc("c0099", "", "gate", ""),
		trackerRoot + "/issues/c0099/check.sh": okCheck,
	}
	f := seedThreeRafts(t, "", extra)

	f.mustZN(f.main, "ready", "R0010")
	// Unfinished base layer must be refused.
	if code, _, errOut := f.zn(f.main, nil, "ready", "R0020", "--on", "R0010", "--optimistic"); code == 0 || !strings.Contains(errOut, "not finished") {
		t.Fatalf("expected unfinished base refusal; got code=%d stderr=%q", code, errOut)
	}
	f.buildFinishedLayer("R0010", "c0010", "pickman/src/a.luau", "return 'a'\n")

	// Plain ready --on without --optimistic must still refuse unrelated rafts (f0399).
	if code, _, errOut := f.zn(f.main, nil, "ready", "R0020", "--on", "R0010"); code == 0 || !strings.Contains(errOut, "nothing in R0020 depends on R0010") {
		t.Fatalf("expected f0399 refusal for plain ready --on; got code=%d stderr=%q", code, errOut)
	}
	// --optimistic requires --on; --on refuses under ZN_DISPATCH=1.
	if code, _, errOut := f.zn(f.main, nil, "ready", "R0020", "--optimistic"); code == 0 || !strings.Contains(errOut, "--on") {
		t.Fatalf("expected --optimistic without --on refusal; got code=%d stderr=%q", code, errOut)
	}
	if code, _, errOut := f.zn(f.main, []string{"ZN_DISPATCH=1"}, "ready", "R0020", "--on", "R0010", "--optimistic"); code == 0 || !strings.Contains(errOut, "dispatch") {
		t.Fatalf("expected ZN_DISPATCH refusal for --on; got code=%d stderr=%q", code, errOut)
	}
	// Mismatched and implicit tributaries must be refused.
	if code, _, errOut := f.zn(f.main, nil, "ready", "R0040", "--on", "R0010", "--optimistic"); code == 0 || !strings.Contains(errOut, "tributary") {
		t.Fatalf("expected mismatched tributary refusal; got code=%d stderr=%q", code, errOut)
	}
	if code, _, errOut := f.zn(f.main, nil, "ready", "R0070", "--on", "R0010", "--optimistic"); code == 0 || !strings.Contains(errOut, "tributary") {
		t.Fatalf("expected implicit tributary refusal; got code=%d stderr=%q", code, errOut)
	}
	// Unmet external depends_on must be refused.
	if code, _, errOut := f.zn(f.main, nil, "ready", "R0080", "--on", "R0010", "--optimistic"); code == 0 || !strings.Contains(errOut, "c0099") {
		t.Fatalf("expected unmet external depends_on refusal naming c0099; got code=%d stderr=%q", code, errOut)
	}

	// Same-tributary optimistic stacking succeeds without depends_on and writes Stack: optimistic.
	f.mustZN(f.main, "ready", "R0020", "--on", "R0010", "--optimistic")
	body := f.git(f.origin, "log", "-1", "--grep=^tracker: ready R0020 ", "--format=%B", "main")
	for _, want := range []string{"Lands: approved", "On: R0010", "Stack: optimistic"} {
		if !strings.Contains(body, want) {
			t.Fatalf("ready R0020 commit body missing %q:\n%s", want, body)
		}
	}
	f.buildFinishedLayer("R0020", "c0020", "pickman/src/b.luau", "return 'b'\n")

	// Non-tip refusal.
	if code, _, errOut := f.zn(f.main, nil, "ready", "R0050", "--on", "R0010", "--optimistic"); code == 0 || (!strings.Contains(errOut, "tip") && !strings.Contains(errOut, "R0020")) {
		t.Fatalf("expected non-tip refusal when stacking R0050 on R0010; got code=%d stderr=%q", code, errOut)
	}

	// Transitive ancestor depends_on (c0090 depends on c0010 in R0010 beneath R0020) succeeds.
	f.mustZN(f.main, "ready", "R0090", "--on", "R0020", "--optimistic")
	f.buildFinishedLayer("R0090", "c0090", "pickman/src/d.luau", "return 'd'\n")

	// Single unrafted issue --on --optimistic succeeds, is NOT marked Light: true, and becomes the new tip.
	f.mustZN(f.main, "ready", "c0060", "--on", "R0090", "--optimistic")
	singleBody := f.git(f.origin, "log", "-1", "--grep=^tracker: ready R", "--format=%B", "main")
	if !strings.Contains(singleBody, "Stack: optimistic") || strings.Contains(singleBody, "Light: true") {
		t.Fatalf("single optimistic ready commit must carry Stack: optimistic and never Light: true:\n%s", singleBody)
	}
	singleSubj := f.git(f.origin, "log", "-1", "--grep=^tracker: ready R", "--format=%s", "main")
	fields := strings.Fields(singleSubj)
	singleRaft := fields[2]
	f.buildFinishedLayer(singleRaft, "c0060", "pickman/src/e.luau", "return 'e'\n")

	// Transitive held-ancestor refusal on the actual finished tip (singleRaft stacked on held R0090).
	f.writeStackHoldRef(f.main, "R0090", "R0010", "rework", "test hold")
	if code, _, errOut := f.zn(f.main, nil, "ready", "R0030", "--on", singleRaft, "--optimistic"); code == 0 || !strings.Contains(errOut, "held") {
		t.Fatalf("expected held ancestor refusal on tip %s; got code=%d stderr=%q", singleRaft, code, errOut)
	}

	// True two-tip fork refusal and reworked-ancestor refusal on a fresh fixture.
	ff := seedThreeRafts(t, "", nil)
	ff.mustZN(ff.main, "ready", "R0010")
	ff.buildFinishedLayer("R0010", "c0010", "pickman/src/a.luau", "return 'a'\n")
	ff.mustZN(ff.main, "ready", "R0020")
	ff.buildFinishedLayer("R0020", "c0020", "pickman/src/b.luau", "return 'b'\n")
	if code, _, errOut := ff.zn(ff.main, nil, "ready", "R0030", "--on", "R0010", "--optimistic"); code == 0 || (!strings.Contains(errOut, "fork") && !strings.Contains(errOut, "R0020")) {
		t.Fatalf("expected two-tip fork refusal naming R0020; got code=%d stderr=%q", code, errOut)
	}

	fr := seedThreeRafts(t, "", nil)
	fr.mustZN(fr.main, "ready", "R0010")
	fr.buildFinishedLayer("R0010", "c0010", "pickman/src/a.luau", "return 'a'\n")
	fr.reworkInProcess(fr.main, "c0010", "code", "rework base")
	if code, _, errOut := fr.zn(fr.main, nil, "ready", "R0020", "--on", "R0010", "--optimistic"); code == 0 || (!strings.Contains(errOut, "rework") && !strings.Contains(errOut, "held")) {
		t.Fatalf("expected reworked-ancestor refusal; got code=%d stderr=%q", code, errOut)
	}
}

func TestAC2_WorkNextOptimisticContinuousFlow(t *testing.T) {
	t.Parallel()
	f := seedThreeRafts(t, "", nil)
	f.mustZN(f.main, "ready", "R0010")
	// While R0010 is active with unfinished layers, work next --optimistic must continue R0010, never plain ready R0020.
	_, midOut, _ := f.zn(f.main, nil, "work", "next", "pipeline", "--optimistic")
	if strings.Contains(midOut, "ready R0020") && !strings.Contains(midOut, "--on R0010") {
		t.Fatalf("work next --optimistic forked onto plain ready R0020 while R0010 is unfinished:\n%s", midOut)
	}

	// Drive R0010 to waiting-on-approval (traced + staged) so ForRaft is Action=="wait".
	f.buildWaitingRaft("R0010", "c0010", "pickman/src/a.luau", "return 'a'\n", true)

	// With unique finished unheld waiting tip R0010, work next recommends ready R0020 --on R0010 --optimistic.
	code, out, errOut := f.zn(f.main, nil, "work", "next", "pipeline", "--optimistic")
	if code != 0 || !strings.Contains(out, "--on R0010 --optimistic") {
		t.Fatalf("expected optimistic ready recommendation on R0010; code=%d out=%q err=%q", code, out, errOut)
	}
	// Without --optimistic, work next must never emit --optimistic.
	_, plainOut, _ := f.zn(f.main, nil, "work", "next", "pipeline")
	if strings.Contains(plainOut, "--optimistic") {
		t.Fatalf("plain work next must not emit --optimistic; got:\n%s", plainOut)
	}

	// Build R0020 on R0010 (traced; stage skipped for onUnlanded), hold R0020, and verify wait on both tributary and ForRaft.
	f.mustZN(f.main, "ready", "R0020", "--on", "R0010", "--optimistic")
	f.buildWaitingRaft("R0020", "c0020", "pickman/src/b.luau", "return 'b'\n", false)
	f.writeStackHoldRef(f.main, "R0020", "R0010", "rework", "test hold")
	_, heldOut, _ := f.zn(f.main, nil, "work", "next", "pipeline", "--optimistic")
	if !strings.Contains(heldOut, "wait") || !strings.Contains(heldOut, "stack resolve") || strings.Contains(heldOut, "ready R0030") {
		t.Fatalf("expected held work next --optimistic to wait naming stack resolve without falling through; got:\n%s", heldOut)
	}
	_, oneHeld, _ := f.zn(f.main, nil, "work", "next", "R0020")
	if !strings.Contains(oneHeld, "wait") || !strings.Contains(oneHeld, "stack resolve") {
		t.Fatalf("expected held ForRaft (work next R0020) to wait naming stack resolve; got:\n%s", oneHeld)
	}

	// Verify CollectHot parity with Collect for Optimistic and StackHold fields via an in-process trackerindex + wire.Server.
	parityProbe := `package main_test
import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/work"
	"znile/internal/live"
	"znile/internal/statebus"
	"znile/internal/trackerindex"
	"znile/internal/where"
	"znile/internal/wire"
)
func TestF0602Probe(t *testing.T) {
	ctx := context.Background()
	repo := os.Getenv("PROBE_DIR")
	liveDir, err := os.MkdirTemp("", "znl-")
	if err != nil { t.Fatalf("MkdirTemp liveDir: %v", err) }
	defer os.RemoveAll(liveDir)
	if realLive, err := filepath.EvalSymlinks(liveDir); err == nil {
		liveDir = realLive
	}
	sock := where.ClientSocket(liveDir)
	if len(sock) >= 104 {
		t.Fatalf("unix socket path exceeds 104 bytes (%d): %s", len(sock), sock)
	}
	var runEnv []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "ZN_LIVE=") && !strings.HasPrefix(kv, "ZN_LIVE_DIR=") {
			runEnv = append(runEnv, kv)
		}
	}
	runEnv = append(runEnv, "ZN_LIVE=", "ZN_LIVE_DIR="+liveDir)
	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: runEnv}
	idx := trackerindex.New(trackerindex.Config{RepoRoot: repo, Bus: bus, Env: runEnv})
	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("idx.Get warm: %v", err)
	}
	core := live.New(live.Config{Host: "test"})
	ln, err := net.Listen("unix", sock)
	if err != nil { t.Fatalf("listen %s: %v", sock, err) }
	srv := &wire.Server{
		Core: core, Dir: liveDir, SockPath: sock,
		IndexWork: func(ctx context.Context, r live.Request) live.Reply {
			snap, hit, err := idx.Get(ctx)
			if err != nil { return live.Reply{"ok": false, "why": err.Error()} }
			res, err := trackerindex.QueryWorkSummary(snap, trackerindex.WorkQuery{
				Project: r.Project, Tributary: r.Tributary, Unit: r.Unit,
			})
			if err != nil { return live.Reply{"ok": false, "why": err.Error()} }
			return live.Reply{
				"ok": true, "hit": hit, "main_commit": res.MainCommitSHA,
				"tracker_tree": res.TrackerTreeSHA, "pre_code_approval_off": res.PreCodeApprovalOff,
				"done_deps": res.DoneDeps, "items": res.ItemsRaw, "rafts": res.RaftsRaw,
				"claims": res.ClaimsRaw, "ready_holders": res.ReadyHoldersRaw,
			}
		},
	}
	srvCtx, cancelSrv := context.WithCancel(ctx)
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.Serve(srvCtx, ln)
	}()
	defer func() {
		cancelSrv()
		_ = ln.Close()
		<-srvDone
	}()
	ge := guardutil.Env{RepoRoot: repo, Environ: runEnv}
	cold, err := work.Collect(ctx, ge, "")
	if err != nil { t.Fatalf("Collect: %v", err) }
	hot, ok := work.CollectHot(ctx, ge, "")
	if !ok { t.Fatalf("CollectHot returned ok=false against live in-process server") }
	find := func(list []work.RaftFact, id string) (work.RaftFact, bool) {
		for _, r := range list { if r.ID == id { return r, true } }
		return work.RaftFact{}, false
	}
	cr, cok := find(cold.Rafts, "R0020")
	hr, hok := find(hot.Rafts, "R0020")
	if !cok || !hok {
		t.Fatalf("R0020 missing: cold=%v hot=%v", cok, hok)
	}
	if !cr.Optimistic || cr.StackHold == "" {
		t.Fatalf("expected positive Optimistic and non-empty StackHold on R0020: opt=%v hold=%q", cr.Optimistic, cr.StackHold)
	}
	if cr.Optimistic != hr.Optimistic || cr.StackHold != hr.StackHold {
		t.Fatalf("Collect/CollectHot mismatch for R0020: cold=(opt=%v hold=%q) hot=(opt=%v hold=%q)", cr.Optimistic, cr.StackHold, hr.Optimistic, hr.StackHold)
	}
}
`
	if code, pout := runOverlayProbe(t, []string{"PROBE_DIR=" + f.main, "PATH=" + f.ghBin + string(os.PathListSeparator) + stripWrapperBin(os.Getenv("PATH"))}, parityProbe); code != 0 {
		t.Fatalf("Collect/CollectHot parity probe failed (%d):\n%s", code, pout)
	}

	// On a forked tributary (two independent waiting active rafts with no On: edge), work next --optimistic waits.
	f2 := seedThreeRafts(t, "", nil)
	f2.mustZN(f2.main, "ready", "R0010")
	f2.buildWaitingRaft("R0010", "c0010", "pickman/src/a.luau", "return 'a'\n", true)
	f2.mustZN(f2.main, "ready", "R0020")
	f2.buildWaitingRaft("R0020", "c0020", "pickman/src/b.luau", "return 'b'\n", true)
	_, forkOut, _ := f2.zn(f2.main, nil, "work", "next", "pipeline", "--optimistic")
	if strings.Contains(forkOut, "ready R0030") || !strings.Contains(forkOut, "wait") {
		t.Fatalf("expected forked tributary to wait without stacking R0030; got:\n%s", forkOut)
	}
}

func TestAC3_OrderedMergeQueueNeverLandsUnapprovedBase(t *testing.T) {
	t.Parallel()
	// Direct stageproof.Decide check: StackHeld: true must refuse auto-land.
	decideProbe := `package main_test
import (
	"testing"
	"znile/internal/stageproof"
)
func TestF0602Probe(t *testing.T) {
	d := stageproof.Decide(stageproof.LandFact{
		Active: true, RaftID: "R0020", AllApproved: true, CleanTree: true,
		OnTopLayer: true, ReviewOK: true, TraceOK: true, LayersFinished: true, StackHeld: true,
	})
	if d.Land {
		t.Fatalf("expected stageproof.Decide to refuse auto-land when StackHeld=true")
	}
}
`
	if code, out := runOverlayProbe(t, nil, decideProbe); code != 0 {
		t.Fatalf("stageproof.Decide StackHeld probe failed (%d):\n%s", code, out)
	}

	f := seedThreeRafts(t, "", nil)
	f.mustZN(f.main, "ready", "R0010")
	wtA := f.buildWaitingRaft("R0010", "c0010", "pickman/src/a.luau", "return 'a'\n", true)
	f.mustZN(f.main, "ready", "R0020", "--on", "R0010", "--optimistic")
	wtB := f.buildWaitingRaft("R0020", "c0020", "pickman/src/b.luau", "return 'b'\n", false)
	f.mustZN(f.main, "ready", "R0030", "--on", "R0020", "--optimistic")
	wtC := f.buildWaitingRaft("R0030", "c0030", "pickman/src/c.luau", "return 'c'\n", false)

	mainBefore := f.git(f.origin, "rev-parse", "refs/heads/main")
	// Approving upper raft C records approval without landing A, B, or C.
	f.approveInProcess(wtC, "c0030")
	if got := f.git(f.origin, "rev-parse", "refs/heads/main"); got != mainBefore {
		t.Fatalf("approving upper raft C must not move main: %s -> %s", mainBefore, got)
	}
	if code, _, errOut := f.zn(wtC, nil, "done", "R0030"); code == 0 || !strings.Contains(errOut, "R0020") {
		t.Fatalf("expected done R0030 to refuse naming R0020; got code=%d stderr=%q", code, errOut)
	}

	// Land R0010 first, restack R0020 onto main, hold R0020, approve c0020 -> done MUST still refuse while held even after R0010 landed.
	f.approveInProcess(wtA, "c0010")
	if _, err := f.gitTry(f.origin, "show", "main:"+trackerRoot+"/rafts/done/R0010/R0010.md"); err != nil {
		f.mustZN(wtA, "done", "R0010")
	}
	f.mustZN(wtB, "restack", "R0020")
	f.writeTrace(wtB, "R0020")
	f.writeStackHoldRef(wtB, "R0020", "R0010", "rework", "held after base landed")
	f.approveInProcess(wtB, "c0020")
	if code, _, errOut := f.zn(wtB, nil, "done", "R0020"); code == 0 || !strings.Contains(errOut, "held") {
		t.Fatalf("expected done R0020 to refuse while held even after R0010 landed; got code=%d stderr=%q", code, errOut)
	}

	// Clear hold on R0020 -> bottom-up landing R0020 then R0030 succeeds.
	f.deleteHoldEverywhere(wtB)
	f.mustZN(wtB, "done", "R0020")
	f.mustZN(wtC, "restack", "R0030")
	f.writeTrace(wtC, "R0030")
	f.mustZN(wtC, "done", "R0030")
	if _, err := f.gitTry(f.origin, "show", "main:"+trackerRoot+"/rafts/done/R0030/R0030.md"); err != nil {
		t.Fatalf("expected R0030 in done/ on origin/main after bottom-up landing: %v", err)
	}
}

func TestAC4_ReworkAndStopHoldUpperRaftsInInbox(t *testing.T) {
	t.Parallel()
	f := seedThreeRafts(t, "", nil)
	f.mustZN(f.main, "ready", "R0010")
	f.buildFinishedLayer("R0010", "c0010", "pickman/src/a.luau", "return 'a'\n")
	f.mustZN(f.main, "ready", "R0020", "--on", "R0010", "--optimistic")
	f.buildFinishedLayer("R0020", "c0020", "pickman/src/b.luau", "return 'b'\n")
	f.mustZN(f.main, "ready", "R0030", "--on", "R0020", "--optimistic")
	wtC := f.buildFinishedLayer("R0030", "c0030", "pickman/src/c.luau", "return 'c'\n")

	// Code-stage rework on active R0010 must hold both R0020 and R0030 with cause "rework".
	f.reworkInProcess(f.main, "c0010", "code", "fix logic")
	for _, rid := range []string{"R0020", "R0030"} {
		raw, err := f.gitTry(f.main, "show", "refs/zn/state/stack-hold:rafts/"+rid+".json")
		if err != nil {
			t.Fatalf("expected hold record for %s after code rework: %v", rid, err)
		}
		if !strings.Contains(raw, "R0010") || !strings.Contains(raw, `"rework"`) {
			t.Fatalf("unexpected hold record for %s: %s", rid, raw)
		}
	}

	// approve --queue must surface held upper rafts with root, cause, detail, and stack resolve.
	_, qOut, qErr := f.zn(f.main, nil, "approve", "--queue")
	if !strings.Contains(qOut, "R0020") || !strings.Contains(qOut, "R0030") || !strings.Contains(qOut, "held:") || !strings.Contains(qOut, "stack resolve") {
		t.Fatalf("expected approve --queue to show R0020/R0030 held with stack resolve; out=%q err=%q", qOut, qErr)
	}

	// Delete refs/zn/state/stack-hold everywhere; live derived holds must STILL block done, approve --queue, and work next R0030.
	f.deleteHoldEverywhere(wtC)
	if code, _, errOut := f.zn(wtC, nil, "done", "R0030"); code == 0 || !strings.Contains(errOut, "held") {
		t.Fatalf("expected done R0030 to refuse under derived hold; got code=%d stderr=%q", code, errOut)
	}
	_, wTrib, _ := f.zn(f.main, nil, "work", "next", "pipeline", "--optimistic")
	if !strings.Contains(wTrib, "rework") || strings.Contains(wTrib, "ready R0050") {
		t.Fatalf("expected work next pipeline --optimistic to direct rework on R0010 without stacking R0050; got:\n%s", wTrib)
	}
	_, wUpper, _ := f.zn(f.main, nil, "work", "next", "R0030")
	if !strings.Contains(wUpper, "wait") || !strings.Contains(wUpper, "stack resolve") {
		t.Fatalf("expected work next R0030 to wait naming stack resolve under derived hold; got:\n%s", wUpper)
	}
	_, qDerived, _ := f.zn(f.main, nil, "approve", "--queue")
	if !strings.Contains(qDerived, "held:") || !strings.Contains(qDerived, "R0020") || !strings.Contains(qDerived, "R0030") {
		t.Fatalf("expected derived holds in approve --queue; got:\n%s", qDerived)
	}

	// Second fixture: rework --stage design on active R0010 upgrades StopActiveRaft's "stopped" hold to "rework".
	fd := seedThreeRafts(t, "", nil)
	fd.mustZN(fd.main, "ready", "R0010")
	fd.buildFinishedLayer("R0010", "c0010", "pickman/src/a.luau", "return 'a'\n")
	fd.mustZN(fd.main, "ready", "R0020", "--on", "R0010", "--optimistic")
	fd.buildFinishedLayer("R0020", "c0020", "pickman/src/b.luau", "return 'b'\n")
	fd.reworkInProcess(fd.main, "c0010", "design", "redesign base")
	rawD, err := fd.gitTry(fd.main, "show", "refs/zn/state/stack-hold:rafts/R0020.json")
	if err != nil || !strings.Contains(rawD, `"rework"`) {
		t.Fatalf("expected design rework to upgrade R0020 hold from stopped to rework; err=%v raw=%q", err, rawD)
	}
	// With base R0010 back in backlog, work next pipeline --optimistic returns wait (never stacking R0050).
	_, wStopped, _ := fd.zn(fd.main, nil, "work", "next", "pipeline", "--optimistic")
	if !strings.Contains(wStopped, "wait") || strings.Contains(wStopped, "ready R0050") {
		t.Fatalf("expected work next pipeline --optimistic to wait on stopped base; got:\n%s", wStopped)
	}
}

func TestAC5_StackHoldChannelValidationAndSync(t *testing.T) {
	t.Parallel()
	probe := `package main_test
import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"znile/internal/statebus"
)
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil { t.Fatalf("git %v: %v\n%s", args, err, string(out)) }
	return strings.TrimSpace(string(out))
}
func writeHolds(t *testing.T, dir string, entries map[string]string, parent string) string {
	t.Helper()
	tree := ""
	for rid, body := range entries {
		h := exec.Command("git", "hash-object", "-w", "--stdin")
		h.Dir = dir
		h.Stdin = strings.NewReader(body)
		bOut, err := h.Output()
		if err != nil { t.Fatalf("hash-object: %v", err) }
		tree += "100644 blob " + strings.TrimSpace(string(bOut)) + "\t" + rid + ".json\n"
	}
	sub := exec.Command("git", "mktree")
	sub.Dir = dir
	sub.Stdin = strings.NewReader(tree)
	subOut, err := sub.Output()
	if err != nil { t.Fatalf("mktree sub: %v", err) }
	root := exec.Command("git", "mktree")
	root.Dir = dir
	if tree != "" {
		root.Stdin = bytes.NewBufferString("040000 tree " + strings.TrimSpace(string(subOut)) + "\trafts\n")
	}
	rootOut, err := root.Output()
	if err != nil { t.Fatalf("mktree root: %v", err) }
	args := []string{"commit-tree", strings.TrimSpace(string(rootOut))}
	if parent != "" { args = append(args, "-p", parent) }
	args = append(args, "-m", "statebus: stack-hold update")
	sha := gitOut(t, dir, args...)
	gitOut(t, dir, "update-ref", "refs/zn/state/stack-hold", sha)
	return sha
}
func TestF0602Probe(t *testing.T) {
	ch := statebus.Channel("stack-hold")
	if !statebus.ValidChannel(ch) {
		t.Fatalf("expected statebus.ValidChannel(%q) to be true", ch)
	}
	valid := "{\"version\":1,\"raft\":\"R0020\",\"root_raft\":\"R0010\",\"cause\":\"rework\",\"detail\":\"fix\",\"created_at\":\"2026-12-20T05:00:00Z\",\"updated_at\":\"2026-12-20T05:00:00Z\"}"
	if err := statebus.ValidateChannelTree(ch, map[string][]byte{"rafts/R0020.json": []byte(valid)}); err != nil {
		t.Fatalf("expected valid hold record accepted: %v", err)
	}
	for _, tc := range []struct{ name, path, body string }{
		{"bad path", "items/R0020.json", valid},
		{"path traversal", "rafts/../R0020.json", valid},
		{"bad version", "rafts/R0020.json", strings.Replace(valid, "\"version\":1", "\"version\":2", 1)},
		{"id mismatch", "rafts/R0020.json", strings.Replace(valid, "\"raft\":\"R0020\"", "\"raft\":\"R0099\"", 1)},
		{"unknown cause", "rafts/R0020.json", strings.Replace(valid, "\"rework\"", "\"mystery\"", 1)},
		{"unknown field", "rafts/R0020.json", strings.Replace(valid, "\"fix\"", "\"fix\",\"extra\":true", 1)},
		{"bad base_sha", "rafts/R0020.json", strings.Replace(valid, "\"fix\"", "\"fix\",\"base_sha\":\"xyz\"", 1)},
		{"bad timestamp", "rafts/R0020.json", strings.Replace(valid, "2026-12-20T05:00:00Z", "not-a-time", 1)},
	} {
		if err := statebus.ValidateChannelTree(ch, map[string][]byte{tc.path: []byte(tc.body)}); err == nil {
			t.Errorf("expected ValidateChannelTree refusal for %s", tc.name)
		}
	}
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	c1 := filepath.Join(tmp, "c1")
	c2 := filepath.Join(tmp, "c2")
	gitOut(t, tmp, "init", "-q", "--bare", "-b", "main", origin)
	gitOut(t, tmp, "clone", "-q", origin, c1)
	gitOut(t, c1, "config", "user.name", "T")
	gitOut(t, c1, "config", "user.email", "t@example.invalid")
	_ = os.WriteFile(filepath.Join(c1, "README"), []byte("seed\n"), 0o644)
	gitOut(t, c1, "add", "README")
	gitOut(t, c1, "commit", "-qm", "seed")
	gitOut(t, c1, "push", "-q", "-u", "origin", "main")
	gitOut(t, tmp, "clone", "-q", origin, c2)
	gitOut(t, c2, "config", "user.name", "T2")
	gitOut(t, c2, "config", "user.email", "t2@example.invalid")
	mainBefore := gitOut(t, origin, "rev-parse", "refs/heads/main")
	b1 := &statebus.Bus{RepoRoot: c1, Remote: "origin"}
	b2 := &statebus.Bus{RepoRoot: c2, Remote: "origin"}
	rec30 := strings.ReplaceAll(valid, "R0020", "R0030")
	rec40 := strings.ReplaceAll(valid, "R0020", "R0040")
	baseSHA := writeHolds(t, c1, map[string]string{"R0020": valid, "R0030": rec30}, "")
	if _, err := b1.SyncChannel(ctx, ch); err != nil { t.Fatalf("b1 seed sync: %v", err) }
	if _, err := b2.SyncChannel(ctx, ch); err != nil { t.Fatalf("b2 seed sync: %v", err) }
	writeHolds(t, c1, map[string]string{"R0030": rec30}, baseSHA)
	writeHolds(t, c2, map[string]string{"R0020": valid, "R0030": rec30, "R0040": rec40}, baseSHA)
	if _, err := b2.SyncChannel(ctx, ch); err != nil { t.Fatalf("b2 push sync: %v", err) }
	if _, err := b1.SyncChannel(ctx, ch); err != nil { t.Fatalf("b1 merge sync: %v", err) }
	ls := gitOut(t, c1, "ls-tree", "-r", "--name-only", "refs/zn/state/stack-hold")
	if strings.Contains(ls, "R0020") || !strings.Contains(ls, "R0030") || !strings.Contains(ls, "R0040") {
		t.Fatalf("3-way merge failed to preserve cleared R0020 and keep R0030/R0040; tree:\n%s", ls)
	}
	// RemapItemIDs must rewrite rafts/<newR>.json, raft, and root_raft.
	if err := b1.RemapItemIDs(ctx, map[string]string{"R0030": "R0031", "R0010": "R0011"}, true, "remap test"); err != nil {
		t.Fatalf("RemapItemIDs: %v", err)
	}
	lsAfter := gitOut(t, c1, "ls-tree", "-r", "--name-only", "refs/zn/state/stack-hold")
	if strings.Contains(lsAfter, "R0030.json") || !strings.Contains(lsAfter, "R0031.json") {
		t.Fatalf("RemapItemIDs failed to move R0030.json -> R0031.json; tree:\n%s", lsAfter)
	}
	remapped := gitOut(t, c1, "show", "refs/zn/state/stack-hold:rafts/R0031.json")
	if !strings.Contains(remapped, "R0031") || !strings.Contains(remapped, "R0011") {
		t.Fatalf("RemapItemIDs failed to rewrite raft/root_raft fields: %s", remapped)
	}
	if got := gitOut(t, origin, "rev-parse", "refs/heads/main"); got != mainBefore {
		t.Fatalf("stack-hold sync/remap moved main: %s -> %s", mainBefore, got)
	}
}
`
	if code, out := runOverlayProbe(t, nil, probe); code != 0 {
		t.Fatalf("AC5 statebus stack-hold validation/sync/remap probe failed (%d):\n%s", code, out)
	}
}

func TestAC6_CascadeRestackRecheckAndFailureHold(t *testing.T) {
	t.Parallel()
	checkB := checkSH(`check "AC1: no break" test ! -f src/break.luau`)
	f := seedThreeRafts(t, checkB, nil)
	f.mustZN(f.main, "ready", "R0010")
	wtA := f.buildFinishedLayer("R0010", "c0010", "pickman/src/a.luau", "return 'a'\n")
	f.mustZN(f.main, "ready", "R0020", "--on", "R0010", "--optimistic")
	wtB := f.buildFinishedLayer("R0020", "c0020", "pickman/src/b.luau", "return 'b'\n")
	f.mustZN(f.main, "ready", "R0030", "--on", "R0020", "--optimistic")
	f.buildFinishedLayer("R0030", "c0030", "pickman/src/c.luau", "return 'c'\n")
	// Unstarted upper raft R0050 (no worktree, no layers) must clear without false hold.
	f.mustZN(f.main, "ready", "R0050", "--on", "R0030", "--optimistic")

	// Red check case.
	writeFile(f.t, wtA, "pickman/src/break.luau", "return true\n")
	f.git(wtA, "add", "-A")
	f.git(wtA, "commit", "-qm", "c0010: break B")
	f.git(wtA, "push", "-q", "origin", "HEAD")
	f.mustZN(wtA, "finish", "c0010")
	if code, _, errOut := f.zn(wtA, nil, "restack", "R0010", "--cascade"); code == 0 {
		t.Fatalf("expected restack R0010 --cascade to fail when R0020 check turns red")
	} else {
		for _, rid := range []string{"R0020", "R0030"} {
			raw, err := f.gitTry(f.main, "show", "refs/zn/state/stack-hold:rafts/"+rid+".json")
			if err != nil || !strings.Contains(raw, "check-red") {
				t.Fatalf("expected %s held with check-red after red cascade; err=%v raw=%q stderr=%q", rid, err, raw, errOut)
			}
		}
	}

	// Fix break.luau and verify passing cascade clears holds (including unstarted R0050).
	f.git(wtA, "rm", "-q", "pickman/src/break.luau")
	f.git(wtA, "commit", "-qm", "c0010: fix B")
	f.git(wtA, "push", "-q", "origin", "HEAD")
	f.mustZN(wtA, "finish", "c0010")
	f.mustZN(wtA, "restack", "R0010", "--cascade")
	for _, rid := range []string{"R0020", "R0030", "R0050"} {
		if raw, err := f.gitTry(f.main, "show", "refs/zn/state/stack-hold:rafts/"+rid+".json"); err == nil {
			t.Fatalf("expected passing cascade to clear hold on %s; still found: %s", rid, raw)
		}
	}

	// Dirty worktree case -> exit 1 and needs-restack on R0020 and R0030.
	writeFile(f.t, wtB, "pickman/src/dirty.luau", "dirty\n")
	if code, _, errOut := f.zn(wtA, nil, "restack", "R0010", "--cascade"); code != 1 {
		t.Fatalf("expected exit 1 on dirty upper worktree; got code=%d stderr=%q", code, errOut)
	}
	for _, rid := range []string{"R0020", "R0030"} {
		raw, err := f.gitTry(f.main, "show", "refs/zn/state/stack-hold:rafts/"+rid+".json")
		if err != nil || !strings.Contains(raw, "needs-restack") {
			t.Fatalf("expected %s held with needs-restack on dirty worktree; err=%v raw=%q", rid, err, raw)
		}
	}

	// Conflict case -> exit 3, cause "conflict", R0030 held & skipped.
	fc := seedThreeRafts(t, "", map[string]string{"pickman/src/shared.luau": "base\n"})
	fc.mustZN(fc.main, "ready", "R0010")
	wtCA := fc.buildFinishedLayer("R0010", "c0010", "pickman/src/shared.luau", "base\n")
	fc.mustZN(fc.main, "ready", "R0020", "--on", "R0010", "--optimistic")
	fc.buildFinishedLayer("R0020", "c0020", "pickman/src/shared.luau", "from-B\n")
	fc.mustZN(fc.main, "ready", "R0030", "--on", "R0020", "--optimistic")
	fc.buildFinishedLayer("R0030", "c0030", "pickman/src/c.luau", "return 'c'\n")
	writeFile(fc.t, wtCA, "pickman/src/shared.luau", "from-A\n")
	fc.git(wtCA, "add", "-A")
	fc.git(wtCA, "commit", "-qm", "c0010: conflict shared")
	fc.git(wtCA, "push", "-q", "origin", "HEAD")
	fc.mustZN(wtCA, "finish", "c0010")
	if code, _, errOut := fc.zn(wtCA, nil, "restack", "R0010", "--cascade"); code != 3 {
		t.Fatalf("expected exit 3 on cascade conflict; got code=%d stderr=%q", code, errOut)
	}
	for _, rid := range []string{"R0020", "R0030"} {
		raw, err := fc.gitTry(fc.main, "show", "refs/zn/state/stack-hold:rafts/"+rid+".json")
		if err != nil || !strings.Contains(raw, "conflict") {
			t.Fatalf("expected %s held with conflict; err=%v raw=%q", rid, err, raw)
		}
	}
}

func TestAC7_StackResolveHumanGuardAndDropTopDown(t *testing.T) {
	t.Parallel()
	// boundcmd PreToolUse guard must refuse stack resolve (directly and via script) while allowing stack <R> and stack status.
	guardProbe := `package main_test
import (
	"testing"
	"znile/internal/boundcmd"
)
func TestF0602Probe(t *testing.T) {
	if v := boundcmd.Check("./zn stack resolve R0020 --action continue", nil); v.OK {
		t.Fatalf("expected boundcmd to refuse stack resolve")
	}
	if v := boundcmd.Check("script -q /dev/null ./zn stack resolve R0020 --action drop", nil); v.OK {
		t.Fatalf("expected boundcmd to refuse stack resolve via script")
	}
	if v := boundcmd.Check("./zn stack R0020", nil); !v.OK {
		t.Fatalf("expected boundcmd to allow stack R0020: %s", v.Say)
	}
	if v := boundcmd.Check("./zn stack status pipeline", nil); !v.OK {
		t.Fatalf("expected boundcmd to allow stack status: %s", v.Say)
	}
}
`
	if code, out := runOverlayProbe(t, nil, guardProbe); code != 0 {
		t.Fatalf("boundcmd stack resolve probe failed (%d):\n%s", code, out)
	}

	f := seedThreeRafts(t, "", nil)
	f.mustZN(f.main, "ready", "R0010")
	f.buildFinishedLayer("R0010", "c0010", "pickman/src/a.luau", "return 'a'\n")
	f.mustZN(f.main, "ready", "R0020", "--on", "R0010", "--optimistic")
	f.buildFinishedLayer("R0020", "c0020", "pickman/src/b.luau", "return 'b'\n")
	f.mustZN(f.main, "ready", "R0030", "--on", "R0020", "--optimistic")
	f.buildFinishedLayer("R0030", "c0030", "pickman/src/c.luau", "return 'c'\n")

	if code, out, errOut := f.zn(f.main, nil, "stack", "status", "pipeline"); code != 0 || !strings.Contains(out, "R0010") || !strings.Contains(out, "R0020") || !strings.Contains(out, "R0030") {
		t.Fatalf("stack status pipeline failed; code=%d out=%q err=%q", code, out, errOut)
	}
	if code, _, errOut := f.zn(f.main, []string{"ZN_DISPATCH=1"}, "stack", "resolve", "R0020", "--action", "continue"); code == 0 || !strings.Contains(errOut, "ZN_DISPATCH") {
		t.Fatalf("expected ZN_DISPATCH refusal for stack resolve; code=%d stderr=%q", code, errOut)
	}
	if code, _, errOut := f.zn(f.main, nil, "stack", "resolve", "R0020", "--action", "continue"); code == 0 || !strings.Contains(errOut, "terminal") {
		t.Fatalf("expected non-TTY refusal for stack resolve; code=%d stderr=%q", code, errOut)
	}

	// On a healthy active ancestor, --action restack sets needs-restack and --action continue clears the hold.
	f.writeStackHoldRef(f.main, "R0020", "R0010", "check-red", "prior check red")
	healthyProbe := `package main_test
import (
	"bytes"
	"context"
	"os"
	"testing"
	"znile/internal/cmd/guardutil"
	cmdstack "znile/internal/cmd/stack"
)
func TestF0602Probe(t *testing.T) {
	var out, errBuf bytes.Buffer
	env := guardutil.Env{
		RepoRoot: os.Getenv("PROBE_DIR"),
		Environ: os.Environ(),
		Stdout: &out,
		Stderr: &errBuf,
		StdinIsTTY: func() bool { return true },
	}
	if code := cmdstack.Run(context.Background(), env, []string{"resolve", "R0020", "--action", "restack"}); code != 0 {
		t.Fatalf("resolve restack on healthy base failed (%d): %s %s", code, out.String(), errBuf.String())
	}
}
`
	if code, out := runOverlayProbe(t, []string{"PROBE_DIR=" + f.main, "PATH=" + f.ghBin + string(os.PathListSeparator) + stripWrapperBin(os.Getenv("PATH"))}, healthyProbe); code != 0 {
		t.Fatalf("healthy restack resolve probe failed (%d):\n%s", code, out)
	}
	if raw, err := f.gitTry(f.main, "show", "refs/zn/state/stack-hold:rafts/R0020.json"); err != nil || !strings.Contains(raw, "needs-restack") {
		t.Fatalf("expected needs-restack after resolve --action restack; err=%v raw=%q", err, raw)
	}
	continueProbe := strings.Replace(healthyProbe, `"restack"`, `"continue"`, 1)
	if code, out := runOverlayProbe(t, []string{"PROBE_DIR=" + f.main, "PATH=" + f.ghBin + string(os.PathListSeparator) + stripWrapperBin(os.Getenv("PATH"))}, continueProbe); code != 0 {
		t.Fatalf("healthy continue resolve probe failed (%d):\n%s", code, out)
	}
	if raw, err := f.gitTry(f.main, "show", "refs/zn/state/stack-hold:rafts/R0020.json"); err == nil {
		t.Fatalf("expected hold deleted after resolve --action continue; found: %s", raw)
	}

	// Stop R0010 so R0020 and R0030 are held on a stopped ancestor: continue/restack refuse, drop stops R0030 before R0020 and clears holds.
	f.mustZN(f.main, "stop", "R0010")
	stopProbe := `package main_test
import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"znile/internal/cmd/guardutil"
	cmdstack "znile/internal/cmd/stack"
)
func TestF0602Probe(t *testing.T) {
	var out, errBuf bytes.Buffer
	env := guardutil.Env{
		RepoRoot: os.Getenv("PROBE_DIR"),
		Environ: os.Environ(),
		Stdout: &out,
		Stderr: &errBuf,
		StdinIsTTY: func() bool { return true },
	}
	if code := cmdstack.Run(context.Background(), env, []string{"resolve", "R0020", "--action", "continue"}); code == 0 {
		t.Fatalf("expected continue on stopped ancestor to refuse; out=%q", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := cmdstack.Run(context.Background(), env, []string{"resolve", "R0020", "--action", "restack"}); code == 0 {
		t.Fatalf("expected restack on stopped ancestor to refuse; out=%q", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := cmdstack.Run(context.Background(), env, []string{"resolve", "R0020", "--action", "drop"}); code != 0 {
		t.Fatalf("stack resolve drop failed (%d): %s", code, errBuf.String())
	}
	iC := strings.Index(out.String(), "R0030")
	iB := strings.Index(out.String(), "R0020")
	if iC < 0 || iB < 0 || iC > iB {
		t.Fatalf("expected top-down drop order (R0030 before R0020); got:\n%s", out.String())
	}
}
`
	if code, out := runOverlayProbe(t, []string{"PROBE_DIR=" + f.main, "PATH=" + f.ghBin + string(os.PathListSeparator) + stripWrapperBin(os.Getenv("PATH"))}, stopProbe); code != 0 {
		t.Fatalf("stopped stack resolve probe failed (%d):\n%s", code, out)
	}
	for _, rid := range []string{"R0020", "R0030"} {
		if raw, err := f.gitTry(f.main, "show", "refs/zn/state/stack-hold:rafts/"+rid+".json"); err == nil {
			t.Fatalf("expected hold cleared for %s after drop; found: %s", rid, raw)
		}
	}
}
