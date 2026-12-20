--!strict
-- c0546 AC1: z-nile/go/internal/cmd/cli and z-nile/go/internal/cmd/query (find, members, stamp, raft-plan, prompt)
-- implement exact Luau CLI parity on c0520's core packages.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	-- c0716 override: keep f0617 hotlist_test unix socket inside jailed TMPDIR (where.SocketDir)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		ZN_LIVE_SOCKDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local CLI_ACCEPTANCE_GO = [==[
package cli_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=c0546",
		"GIT_AUTHOR_EMAIL=c0546@example.invalid",
		"GIT_COMMITTER_NAME=c0546",
		"GIT_COMMITTER_EMAIL=c0546@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestC0546CliPrimitivesAndGuards(t *testing.T) {
	// ParseFlags parity: boolean flags vs valued flags vs bare "--" (which starts with "-" and takes next arg, matching main.luau)
	pos, opts := cli.ParseFlags([]string{"--check", "--project", "z-nile", "c0010", "--kind", "final"}, nil)
	if !slices.Equal(pos, []string{"c0010"}) {
		t.Fatalf("pos = %v, want [c0010]", pos)
	}
	if !slices.Equal(opts["--check"], []string{"true"}) {
		t.Fatalf("--check = %v", opts["--check"])
	}
	if !slices.Equal(opts["--project"], []string{"z-nile"}) {
		t.Fatalf("--project = %v", opts["--project"])
	}
	if !slices.Equal(opts["--kind"], []string{"final"}) {
		t.Fatalf("--kind = %v", opts["--kind"])
	}
	posDD, optsDD := cli.ParseFlags([]string{"--", "c0010"}, nil)
	if len(posDD) != 0 || !slices.Equal(optsDD["--"], []string{"c0010"}) {
		t.Fatalf("ParseFlags(-- c0010) = (%v, %v), want ([], map[--:[c0010]])", posDD, optsDD)
	}

	// LenientFront parity: missing fence -> empty, blank lines skipped, CRLF fence -> empty, hyphenated keys preserved
	if len(cli.LenientFront("no front matter\n")) != 0 {
		t.Fatal("LenientFront on plain text should be empty")
	}
	if len(cli.LenientFront("---\r\nslug: crlf\r\n---\r\n")) != 0 {
		t.Fatal("LenientFront on CRLF fence should be empty")
	}
	lf := cli.LenientFront("---\nid: c0010\n\nslug: ok-slug\ndesigned-by: tester\nnot a kv line\n---\n")
	if lf["slug"] != "ok-slug" || lf["designed-by"] != "tester" {
		t.Fatalf("LenientFront = %v", lf)
	}

	// Status & CryptoStamp parity (24-word list, closed accepted, cross-call distinctness)
	if len(cli.StatusWords) != 24 {
		t.Fatalf("StatusWords len = %d, want 24", len(cli.StatusWords))
	}
	for _, st := range []string{"new", "preparing", "prepared", "active", "done", "closed"} {
		if got, ok := cli.ParseStatus(st); !ok || got != st {
			t.Fatalf("ParseStatus(%q) = (%q, %v)", st, got, ok)
		}
	}
	if _, ok := cli.ParseStatus("bogus"); ok {
		t.Fatal("ParseStatus(bogus) should fail")
	}
	s1, err := cli.CryptoStamp("new")
	if err != nil {
		t.Fatalf("CryptoStamp: %v", err)
	}
	s2, err := cli.CryptoStamp("new")
	if err != nil {
		t.Fatalf("CryptoStamp: %v", err)
	}
	s3, err := cli.CryptoStamp("new")
	if err != nil {
		t.Fatalf("CryptoStamp: %v", err)
	}
	if s1 == s2 && s2 == s3 {
		t.Fatalf("CryptoStamp produced identical values: %q", s1)
	}
	if got, ok := cli.ParseStatus(s1); !ok || got != "new" {
		t.Fatalf("ParseStatus(%q) = (%q, %v)", s1, got, ok)
	}

	// CallerPath parity: relative ZN_CWD and ZN_ABSOLUTE_PATHS=1
	repo := t.TempDir()
	phys, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	rel := cli.CallerPath(phys, []string{"ZN_TOP=" + phys, "ZN_CWD=pickman"}, ".trackers/z-nile/issues/c0010")
	if rel != "../.trackers/z-nile/issues/c0010" {
		t.Fatalf("CallerPath relative = %q", rel)
	}
	abs := cli.CallerPath(phys, []string{"ZN_ABSOLUTE_PATHS=1"}, ".trackers/z-nile/issues/c0010")
	if abs != phys+"/.trackers/z-nile/issues/c0010" {
		t.Fatalf("CallerPath absolute = %q", abs)
	}

	// GuardRepoRoot fails closed on missing .git inside enclosing repo (foreign-repo env test runs in cli_test.go)
	parent := t.TempDir()
	runGit(t, parent, "init", "-q", "-b", "main")
	sub := filepath.Join(parent, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := cli.GuardRepoRoot(context.Background(), sub, os.Environ()); err == nil || !strings.Contains(err.Error(), "refusing to run") {
		t.Fatalf("GuardRepoRoot should refuse subdir without .git, got %v", err)
	}
	if err := cli.GuardRepoRoot(context.Background(), parent, os.Environ()); err != nil {
		t.Fatalf("GuardRepoRoot refused real repo root: %v", err)
	}

	// RecordSpecTrace fails closed before writing any entry when one entry is invalid
	traceBase := t.TempDir()
	physTrace, _ := filepath.EvalSymlinks(traceBase)
	goodDir := filepath.Join(physTrace, ".cache", "spec-trace", "ok")
	if err := os.MkdirAll(goodDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := cli.RecordSpecTrace(goodDir+":"+filepath.Join(physTrace, "not-cache"), "find"); err == nil {
		t.Fatal("RecordSpecTrace should refuse invalid second entry")
	}
	if _, err := os.Stat(filepath.Join(goodDir, "find")); err == nil {
		t.Fatal("RecordSpecTrace wrote to first entry despite invalid second entry")
	}
	if err := cli.RecordSpecTrace(goodDir, "find"); err != nil {
		t.Fatalf("RecordSpecTrace valid entry failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(goodDir, "find")); err != nil {
		t.Fatalf("RecordSpecTrace did not create marker: %v", err)
	}
}
]==]

local QUERY_BASIC_ACCEPTANCE_GO = [==[
package query_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=c0546",
		"GIT_AUTHOR_EMAIL=c0546@example.invalid",
		"GIT_COMMITTER_NAME=c0546",
		"GIT_COMMITTER_EMAIL=c0546@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func execQuery(dir string, env []string, name string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code, handled := query.Run(context.Background(), name, args, query.Options{
		Dir:    dir,
		Env:    env,
		Stdout: &out,
		Stderr: &errOut,
	})
	if !handled {
		return -1, out.String(), errOut.String()
	}
	return code, out.String(), errOut.String()
}

func TestC0546BasicQueryCommands(t *testing.T) {
	base := t.TempDir()
	physBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(physBase, "origin.git")
	mainDir := filepath.Join(physBase, "main")
	wtDir := filepath.Join(physBase, "wt")
	runGit(t, physBase, "init", "--bare", "-q", "-b", "main", bare)
	runGit(t, physBase, "clone", "-q", bare, mainDir)

	writeFile(t, filepath.Join(mainDir, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "c0010", "c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: Prepared solo\nslug: prepared-solo\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-07\nstatus: prepared-amber-otter-lynx\n---\n\n# c0010\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "active", "c0020", "c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Active item\nslug: active-item\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-07\nstatus: active-jolly-falcon-lynx\n---\n\n# c0020\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "rafts", "active", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: chore\ntitle: Active raft\nslug: active-raft\nsingle: true\nissues: [c0020]\ndesign: ready\ncreated: 2026-12-07\nstatus: active-jolly-falcon-lynx\n---\n\n# R0010\n")
	runGit(t, mainDir, "add", "-A")
	runGit(t, mainDir, "commit", "-qm", "seed")
	runGit(t, mainDir, "push", "-q", "origin", "main")
	runGit(t, mainDir, "worktree", "add", "-q", "-b", "wt-branch", wtDir)

	// find: root, subdir, missing arg, invalid id, missing id
	code, out, errOut := execQuery(mainDir, nil, "find", "c0010")
	if code != 0 || strings.TrimSpace(out) != ".trackers/z-nile/issues/c0010" {
		t.Fatalf("find c0010 = (%d, %q, %q)", code, out, errOut)
	}
	code, out, errOut = execQuery(mainDir, []string{"ZN_TOP=" + mainDir, "ZN_CWD=pickman"}, "find", "c0010")
	if code != 0 || strings.TrimSpace(out) != "../.trackers/z-nile/issues/c0010" {
		t.Fatalf("find from subdir = (%d, %q, %q)", code, out, errOut)
	}
	if c, _, e := execQuery(mainDir, nil, "find"); c != 1 || strings.TrimSpace(e) != "usage: find <id>" {
		t.Fatalf("find no args = (%d, %q)", c, e)
	}
	if c, _, e := execQuery(mainDir, nil, "find", "c9999"); c != 1 || strings.TrimSpace(e) != "tracker find: no such tracker item: c9999" {
		t.Fatalf("find missing = (%d, %q)", c, e)
	}

	// members: real raft vs unknown raft (exit 0 empty) vs missing arg
	code, out, errOut = execQuery(mainDir, nil, "members", "R0010")
	if code != 0 || strings.TrimSpace(out) != ".trackers/z-nile/issues/active/c0020" {
		t.Fatalf("members R0010 = (%d, %q, %q)", code, out, errOut)
	}
	if c, o, e := execQuery(mainDir, nil, "members", "R9999"); c != 0 || o != "" || e != "" {
		t.Fatalf("members unknown = (%d, %q, %q)", c, o, e)
	}
	if c, _, e := execQuery(mainDir, nil, "members"); c != 1 || strings.TrimSpace(e) != "usage: members <R-id>" {
		t.Fatalf("members no args = (%d, %q)", c, e)
	}

	// stamp: valid (including closed) and invalid
	if c, o, e := execQuery(mainDir, nil, "stamp", "closed"); c != 0 || !strings.HasPrefix(o, "closed-") || e != "" {
		t.Fatalf("stamp closed = (%d, %q, %q)", c, o, e)
	}
	if c, _, e := execQuery(mainDir, nil, "stamp", "bogus"); c != 1 || strings.TrimSpace(e) != "usage: stamp <new|preparing|prepared|active|done>" {
		t.Fatalf("stamp bogus = (%d, %q)", c, e)
	}

	// raft-plan: lists prepared raftless c0010, refuses --apply in main checkout, allows --apply in linked worktree
	// c0716 override: accept either legacy f0464 skip wording or f0715 standalone skip wording
	isValidSkip := func(s string) bool {
		t := strings.TrimSpace(s)
		return strings.HasPrefix(t, "skip c0010: ") &&
			!strings.Contains(t, "\n") &&
			strings.Contains(t, "./zn ready c0010") &&
			!strings.Contains(t, "new raft") &&
			!strings.Contains(t, "fold ")
	}
	code, out, errOut = execQuery(mainDir, nil, "raft-plan")
	if code != 0 || !isValidSkip(out) {
		t.Fatalf("raft-plan = (%d, %q, %q)", code, out, errOut)
	}
	if c, _, e := execQuery(mainDir, nil, "raft-plan", "--apply"); c != 1 || !strings.Contains(e, "raft-plan --apply must run inside a worktree") {
		t.Fatalf("raft-plan --apply in main = (%d, %q)", c, e)
	}
	if c, o, e := execQuery(wtDir, nil, "raft-plan", "--apply"); c != 0 || !isValidSkip(o) || e != "" {
		t.Fatalf("raft-plan --apply in wt = (%d, %q, %q)", c, o, e)
	}

	// prompt: missing prompt.md refused, present prompt.md prints exact bytes and --path from linked worktree
	if c, _, e := execQuery(wtDir, nil, "prompt", "c0010"); c != 1 || !strings.Contains(e, "prompt takes a raft id") {
		t.Fatalf("prompt issue id = (%d, %q)", c, e)
	}
	if c, _, e := execQuery(wtDir, nil, "prompt", "R9999"); c != 1 || !strings.Contains(e, "R9999 is not readied") {
		t.Fatalf("prompt unreadied = (%d, %q)", c, e)
	}
	if c, _, e := execQuery(wtDir, nil, "prompt", "R0010"); c != 1 || !strings.Contains(e, "no prompt for R0010") {
		t.Fatalf("prompt missing file = (%d, %q)", c, e)
	}
	promptFile := filepath.Join(mainDir, ".trackers", "z-nile", "rafts", "active", "R0010", "prompt.md")
	writeFile(t, promptFile, "PROMPT BODY LINE 1\nNO EXTRA NEWLINE")
	if c, o, e := execQuery(wtDir, nil, "prompt", "R0010"); c != 0 || o != "PROMPT BODY LINE 1\nNO EXTRA NEWLINE" || e != "" {
		t.Fatalf("prompt body = (%d, %q, %q)", c, o, e)
	}
	if c, o, e := execQuery(wtDir, nil, "prompt", "R0010", "--path"); c != 0 || strings.TrimSpace(o) != promptFile || e != "" {
		t.Fatalf("prompt --path = (%d, %q, %q)", c, o, e)
	}
}
]==]

return t.spec("c0546 AC1: Go internal/cmd/cli and basic query commands", function(it)
	it(
		"z-nile/go/internal/cmd/cli and z-nile/go/internal/cmd/query (find, members, stamp, raft-plan, prompt) pass unit tests and black-box parity checks",
		function()
			local top = checkout()
			local cliDir = `{top}/z-nile/go/internal/cmd/cli`
			local queryDir = `{top}/z-nile/go/internal/cmd/query`
			t.expect(fs.isDir(cliDir)).toBe(true)
			t.expect(fs.isDir(queryDir)).toBe(true)

			local base = `{fixture.physical(".") or "."}/.cache/c0546-cli-basic`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			fs.writeFile(`{godir}/internal/cmd/cli/c0546_acceptance_test.go`, CLI_ACCEPTANCE_GO)
			fs.writeFile(
				`{godir}/internal/cmd/query/c0546_basic_acceptance_test.go`,
				QUERY_BASIC_ACCEPTANCE_GO
			)

			local env = goEnv(base)
			local res =
				runGoTest(godir, env, { "-v", "-count=1", "./internal/cmd/cli", "./internal/cmd/query" })
			if not res.ok then
				error(`go test failed ({res.code}):\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(string.find(res.stdout, "TestC0546CliPrimitivesAndGuards", 1, true) ~= nil).toBe(true)
			t.expect(string.find(res.stdout, "--- PASS: TestGuardRepoRootRefusesForeignRepo", 1, true) ~= nil)
				.toBe(true)
			t.expect(string.find(res.stdout, "TestC0546BasicQueryCommands", 1, true) ~= nil).toBe(true)
		end
	)
end)
