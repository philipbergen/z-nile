--!strict
-- c0521 AC3: z-nile/go/internal/cmd/reap implements exact parity with z-nile/engine/reap.luau
-- and z-nile/engine/cmd/reap.luau (parsing, markers/conversations, leak rules, option refusals,
-- --auto fail-closed guard, snapshot-verified signaling, and O_APPEND logging).
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/c0521-reap-cmd.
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
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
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

local REAP_ACCEPTANCE_GO = [==[
package reap_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/cmd/reap"
)

func pidList(targets []reap.Target) []int {
	out := make([]int, 0, len(targets))
	for _, tgt := range targets {
		out = append(out, tgt.Proc.PID)
	}
	sort.Ints(out)
	return out
}

func TestC0521ReapPureParsingAndMarkers(t *testing.T) {
	psText := strings.Join([]string{
		"72711     1   501 14:02:11 840:12.40 Sat Oct 31 13:00:00 2026     lune run p2.luau check a b",
		"    9  7346    -2    05:09     0:01.00 Sun Nov  1 03:35:12 2026 /bin/sh -c x",
		"   10     1     0 05-17:14:35  83:38.18 Mon Oct 26 11:28:38 2026 /sbin/launchd",
		"not a ps line",
	}, "\n")
	procs, problems := reap.Parse(psText)
	if len(procs) != 3 || len(problems) != 1 || !strings.Contains(problems[0], "not a ps line") {
		t.Fatalf("Parse = (%d procs, %v problems)", len(procs), problems)
	}
	if procs[0].PID != 72711 || procs[0].Age != 14*3600+2*60+11 || procs[0].CPU != 840*60+12 {
		t.Fatalf("proc[0] = %+v", procs[0])
	}
	if procs[1].UID != -2 || procs[1].Age != 5*60+9 {
		t.Fatalf("proc[1] negative uid = %+v", procs[1])
	}
	if procs[2].Age != 5*86400+17*3600+14*60+35 {
		t.Fatalf("proc[2] days age = %+v", procs[2])
	}

	// Trailing newline in clean ps output produces 0 problems (F3)
	cleanProcs, cleanProblems := reap.Parse("72711     1   501 14:02:11 840:12.40 Sat Oct 31 13:00:00 2026     lune run p2.luau\n")
	if len(cleanProcs) != 1 || len(cleanProblems) != 0 {
		t.Fatalf("trailing newline Parse = (%d procs, %v problems), want (1, 0)", len(cleanProcs), cleanProblems)
	}

	// Framework Python recognized as python3
	fw := "/Library/Frameworks/Python.framework/Versions/3.12/Resources/Python.app/Contents/MacOS/Python -c x"
	if !reap.IsFrameworkPython(fw) || reap.Name(fw) != "python3" {
		t.Fatalf("framework python mismatch")
	}
	if reap.Name("-/bin/zsh") != "zsh" {
		t.Fatalf("login dash Name = %q", reap.Name("-/bin/zsh"))
	}

	// Markers and Conversations only read strictly after proc.Command prefix
	mProcs := []reap.Proc{
		{PID: 100, Command: "lune run x"},
		{PID: 102, Command: "grep ZN_BOUNDED_DEADLINE=1793400000 file"},
		{PID: 104, Command: "perl -e sleep"},
	}
	psEnv := strings.Join([]string{
		"  100 lune run x SECRET=1 ZN_BOUNDED_DEADLINE=1793400000 ANTIGRAVITY_CONVERSATION_ID=conv-1 HOME=/h",
		"  102 grep ZN_BOUNDED_DEADLINE=1793400000 file ANTIGRAVITY_CONVERSATION_ID=conv-2 HOME=/h",
		"  104 perl -e changed ZN_BOUNDED_DEADLINE=1793400000 ANTIGRAVITY_CONVERSATION_ID=conv-3",
	}, "\n")
	markers := reap.Markers(psEnv, mProcs)
	if markers[100] != "1793400000" || markers[102] != "" || markers[104] != "" {
		t.Fatalf("Markers = %v", markers)
	}
	convs := reap.Conversations(psEnv, mProcs)
	if convs[100] != "conv-1" || convs[102] != "conv-2" || convs[104] != "" {
		t.Fatalf("Conversations = %v", convs)
	}
}

func TestC0521ReapDecideRulesAndCheckOptions(t *testing.T) {
	const now int64 = 1793500000
	const me = 501
	root := "/Users/me/code/pickman"
	scope := reap.BuildScope(root, "501", "/private/var/folders/ab/T", nil)
	if !scope.SessionAnywhere || len(scope.Roots) != 1 || scope.Roots[0] != root {
		t.Fatalf("BuildScope = %+v", scope)
	}
	baseOpts := reap.Options{
		UID:             me,
		Now:             now,
		MinAge:          60,
		Grace:           5,
		Roots:           scope.Roots,
		Scratch:         scope.Scratch,
		Self:            []int{7, 8},
		SessionAnywhere: scope.SessionAnywhere,
	}

	// 1. Orphan + child dedup, live owner kept, legit git maintenance kept, young watch-net sheltered
	netCmd := "bash -c " + reap.NetScript + " " + reap.NetArgv0 + " /Users/me/code/pickman /log /r /e 120 3600"
	procs := []reap.Proc{
		{PID: 100, PPID: 1, UID: me, Age: 60, CPU: 1, Start: "S1", Command: "lune run p.luau", Cwd: root},
		{PID: 101, PPID: 100, UID: me, Age: 60, CPU: 1, Start: "S2", Command: "sleep 10", Cwd: root},
		{PID: 200, PPID: 1, UID: me, Age: 59, CPU: 0, Start: "S3", Command: "sleep 10", Cwd: root},
		{PID: 300, PPID: 1, UID: me, Age: 120, CPU: 0, Start: "S4", Command: "git maintenance run", Cwd: root},
		{PID: 301, PPID: 300, UID: me, Age: 120, CPU: 0, Start: "S5", Command: "git repack", Cwd: root},
		{PID: 400, PPID: 1, UID: me, Age: 120, CPU: 0, Start: "S6", Command: netCmd, Cwd: root},
		{PID: 401, PPID: 400, UID: me, Age: 120, CPU: 0, Start: "S7", Command: "lune run watch-net", Cwd: root},
		{PID: 500, PPID: 999, UID: me, Age: 10, CPU: 0, Start: "S8", Command: "lune run bound", Cwd: root, Deadline: "1793499990"},
		{PID: 999, PPID: 1, UID: me, Age: 500, CPU: 0, Start: "S9", Command: "claude", Cwd: "/"},
	}
	targets := reap.Decide(procs, baseOpts)
	got := pidList(targets)
	if len(got) != 2 || got[0] != 100 || got[1] != 500 {
		t.Fatalf("Decide pids = %v, want [100 500]", got)
	}
	// Check FormatLine includes child count and never leaks env
	line100 := reap.FormatLine(targets[0], "stopped")
	if !strings.Contains(line100, "+1 child(ren)") || !strings.Contains(line100, "orphaned (its parent is gone)") {
		t.Fatalf("FormatLine = %q", line100)
	}

	// 2. Agy conversation isolation stops only target conversation and never crosses nested SESSION_CLIS
	agyProcs := []reap.Proc{
		{PID: 10, PPID: 1, UID: me, Age: 200, Command: "agy", Cwd: "/"},
		{PID: 20, PPID: 10, UID: me, Age: 10, Command: "zsh -c work", Cwd: root, Conversation: "c1"},
		{PID: 30, PPID: 10, UID: me, Age: 10, Command: "zsh -c other", Cwd: root, Conversation: "c2"},
		{PID: 40, PPID: 10, UID: me, Age: 10, Command: "claude", Cwd: root, Conversation: "c1"},
	}
	agyOpts := baseOpts
	agyOpts.Under = 10
	agyOpts.HasUnder = true
	agyOpts.Conversation = "c1"
	agyGot := pidList(reap.Decide(agyProcs, agyOpts))
	if len(agyGot) != 1 || agyGot[0] != 20 {
		t.Fatalf("agy conversation Decide = %v, want [20]", agyGot)
	}

	// 3. CheckOptions refusals and agy --under acceptance (F3)
	if msg := reap.CheckOptions(reap.CheckArgs{Roots: []string{"/"}, Home: "/Users/me", MinAge: 60}); msg == "" {
		t.Fatal("expected refusal for --root /")
	}
	if msg := reap.CheckOptions(reap.CheckArgs{Roots: []string{"/a/../b"}, Home: "/Users/me", MinAge: 60}); msg == "" {
		t.Fatal("expected refusal for ..")
	}
	if msg := reap.CheckOptions(reap.CheckArgs{MinAge: 5, Home: "/Users/me"}); msg == "" {
		t.Fatal("expected refusal for --min-age < 60 without --root")
	}
	if msg := reap.CheckOptions(reap.CheckArgs{Under: 1, HasUnder: true, MinAge: 60, Home: "/Users/me"}); msg == "" {
		t.Fatal("expected refusal for --under 1")
	}
	if msg := reap.CheckOptions(reap.CheckArgs{Under: 42, HasUnder: true, UnderIsClaude: false, MinAge: 60, Home: "/Users/me"}); msg == "" {
		t.Fatal("expected refusal for non-claude --under without --root")
	}
	if msg := reap.CheckOptions(reap.CheckArgs{Under: 10, HasUnder: true, UnderIsClaude: reap.SessionCLIs[reap.Name("agy --dangerously-skip-permissions")], MinAge: 60, Home: "/Users/me"}); msg != "" {
		t.Fatalf("expected agy --under without --root to be accepted, got %q", msg)
	}
}

func TestC0521ReapRunnerAutoGuardAndSignaling(t *testing.T) {
	// 1. --auto skips silently (exit 0) when Guarded returns true
	var autoErr bytes.Buffer
	execCalled := false
	codeAuto := reap.Run(context.Background(), []string{"--auto"}, reap.Runner{
		GOOS:   "darwin",
		UID:    501,
		PID:    99,
		Stderr: &autoErr,
		Guarded: func(context.Context, string, []string) bool {
			return true
		},
		Exec: func(context.Context, string, []string, string, ...string) (string, string, int, error) {
			execCalled = true
			return "", "", 0, nil
		},
	})
	if codeAuto != 0 || execCalled || autoErr.String() != "" {
		t.Fatalf("--auto guarded = (%d, exec=%v, stderr=%q)", codeAuto, execCalled, autoErr.String())
	}

	// 2. Non-macOS exits 2 (and 0 under --quiet)
	var linErr bytes.Buffer
	if c := reap.Run(context.Background(), nil, reap.Runner{GOOS: "linux", Stderr: &linErr}); c != 2 || !strings.Contains(linErr.String(), "macOS only") {
		t.Fatalf("linux reap = %d %q", c, linErr.String())
	}
	if c := reap.Run(context.Background(), []string{"--quiet"}, reap.Runner{GOOS: "linux"}); c != 0 {
		t.Fatalf("linux quiet reap = %d", c)
	}

	// 3. Snapshot-verified signaling: pid 500 stopped on TERM; pid 600 reused lstart -> left alone; --log written
	logFile := filepath.Join(t.TempDir(), "reaped.log")
	psMain := strings.Join([]string{
		"  500     1   501 05:00 0:01.00 Sat Oct 31 13:00:00 2026 perl -e sleep",
		"  600     1   501 05:00 0:01.00 Sat Oct 31 13:01:00 2026 perl -e sleep",
	}, "\n")
	var signaled []int
	psCheckCount := 0
	var runErr bytes.Buffer
	code := reap.Run(context.Background(), []string{"--min-age", "0", "--root", "/fixture/in", "--log", logFile}, reap.Runner{
		GOOS:   "darwin",
		UID:    501,
		PID:    99,
		Home:   "/Users/me",
		Now:    func() time.Time { return time.Unix(1793500000, 0) },
		Stderr: &runErr,
		Sleep:  func(time.Duration) {},
		Signal: func(pid int, sig syscall.Signal) error {
			signaled = append(signaled, pid)
			return nil
		},
		Exec: func(_ context.Context, _ string, _ []string, name string, args ...string) (string, string, int, error) {
			if name == "env" && len(args) >= 2 && args[1] == "ps" {
				joined := strings.Join(args, " ")
				if strings.Contains(joined, "lstart=,command=") {
					return psMain, "", 0, nil
				}
				if strings.Contains(joined, "-E") {
					return "", "", 0, nil
				}
				if strings.Contains(joined, "pid=,stat=,lstart=") {
					psCheckCount++
					if psCheckCount == 1 {
						// 500 matches snapshot; 600 has different lstart (reused PID)
						return "500 S Sat Oct 31 13:00:00 2026\n600 S Sat Oct 31 13:59:59 2026\n", "", 0, nil
					}
					// After TERM, 500 is gone
					return "", "", 0, nil
				}
			}
			if name == "lsof" {
				return "p500\nn/fixture/in\np600\nn/fixture/in\n", "", 0, nil
			}
			if name == "getconf" {
				return "", "", 0, nil
			}
			return "", "", 0, nil
		},
	})
	if code != 0 {
		t.Fatalf("reap run = %d, stderr=%q", code, runErr.String())
	}
	if len(signaled) != 1 || signaled[0] != 500 {
		t.Fatalf("signaled = %v, want [500] only (600 had reused lstart)", signaled)
	}
	if !strings.Contains(runErr.String(), "reap: stopped pid 500") || !strings.Contains(runErr.String(), "left alone (changed since the snapshot)") {
		t.Fatalf("stderr = %q", runErr.String())
	}
	logBytes, err := os.ReadFile(logFile)
	if err != nil || !strings.Contains(string(logBytes), "reap: stopped pid 500") {
		t.Fatalf("log = %q, err=%v", string(logBytes), err)
	}

	// 4. Unreadable ps line under --quiet skips signaling and returns 0 (F3)
	var quietErr bytes.Buffer
	quietSignals := 0
	codeQuiet := reap.Run(context.Background(), []string{"--quiet", "--min-age", "0", "--root", "/fixture/in"}, reap.Runner{
		GOOS:   "darwin",
		UID:    501,
		PID:    99,
		Home:   "/Users/me",
		Stderr: &quietErr,
		Signal: func(int, syscall.Signal) error { quietSignals++; return nil },
		Exec: func(_ context.Context, _ string, _ []string, name string, args ...string) (string, string, int, error) {
			if name == "env" && strings.Contains(strings.Join(args, " "), "lstart=,command=") {
				return "  500     1   501 05:00 0:01.00 Sat Oct 31 13:00:00 2026 perl -e sleep\nmalformed line\n", "", 0, nil
			}
			return "", "", 0, nil
		},
	})
	if codeQuiet != 0 || quietSignals != 0 || !strings.Contains(quietErr.String(), "reap: skipped (1 unreadable ps lines)") {
		t.Fatalf("quiet unreadable ps = (%d, signals=%d, stderr=%q)", codeQuiet, quietSignals, quietErr.String())
	}

	// 5. Default scope (no --root) outside a git repo fails closed with 0 signals (exit 1 normal, exit 0 skipped under --auto) (F3)
	nonGitDir := t.TempDir()
	var ngErr bytes.Buffer
	ngSignals := 0
	codeNG := reap.Run(context.Background(), nil, reap.Runner{
		GOOS:   "darwin",
		UID:    501,
		PID:    99,
		Home:   "/Users/me",
		Dir:    nonGitDir,
		Stderr: &ngErr,
		Signal: func(int, syscall.Signal) error { ngSignals++; return nil },
		Exec: func(_ context.Context, _ string, _ []string, name string, args ...string) (string, string, int, error) {
			if name == "env" && strings.Contains(strings.Join(args, " "), "lstart=,command=") {
				return "  500     1   501 05:00 0:01.00 Sat Oct 31 13:00:00 2026 perl -e sleep\n", "", 0, nil
			}
			if name == "git" {
				return "", "fatal: not a git repository", 128, os.ErrInvalid
			}
			return "", "", 0, nil
		},
	})
	if codeNG != 1 || ngSignals != 0 {
		t.Fatalf("non-git reap = (%d, signals=%d, stderr=%q), want (1, 0)", codeNG, ngSignals, ngErr.String())
	}
	var ngAutoErr bytes.Buffer
	ngAutoSignals := 0
	codeNGAuto := reap.Run(context.Background(), []string{"--auto"}, reap.Runner{
		GOOS:    "darwin",
		UID:     501,
		PID:     99,
		Home:    "/Users/me",
		Dir:     nonGitDir,
		Stderr:  &ngAutoErr,
		Guarded: func(context.Context, string, []string) bool { return false },
		Signal:  func(int, syscall.Signal) error { ngAutoSignals++; return nil },
		Exec: func(_ context.Context, _ string, _ []string, name string, args ...string) (string, string, int, error) {
			if name == "env" && strings.Contains(strings.Join(args, " "), "lstart=,command=") {
				return "  500     1   501 05:00 0:01.00 Sat Oct 31 13:00:00 2026 perl -e sleep\n", "", 0, nil
			}
			if name == "git" {
				return "", "fatal: not a git repository", 128, os.ErrInvalid
			}
			return "", "", 0, nil
		},
	})
	if codeNGAuto != 0 || ngAutoSignals != 0 || !strings.Contains(ngAutoErr.String(), "reap: skipped") {
		t.Fatalf("non-git reap --auto = (%d, signals=%d, stderr=%q), want (0, 0, skipped)", codeNGAuto, ngAutoSignals, ngAutoErr.String())
	}

	// 6. --session-end with no session ancestor exits 0 with 0 signals (never trips CheckOptions on Under=0) (F3)
	var seErr bytes.Buffer
	seSignals := 0
	codeSE := reap.Run(context.Background(), []string{"--session-end", "--root", "/fixture/in"}, reap.Runner{
		GOOS:   "darwin",
		UID:    501,
		PID:    99,
		Home:   "/Users/me",
		Stderr: &seErr,
		Signal: func(int, syscall.Signal) error { seSignals++; return nil },
		Exec: func(_ context.Context, _ string, _ []string, name string, args ...string) (string, string, int, error) {
			if name == "env" && strings.Contains(strings.Join(args, " "), "lstart=,command=") {
				return "   99     1   501 00:01 0:00.01 Sat Oct 31 13:00:00 2026 zn reap\n", "", 0, nil
			}
			return "", "", 0, nil
		},
	})
	if codeSE != 0 || seSignals != 0 || !strings.Contains(seErr.String(), "no leaked processes") {
		t.Fatalf("--session-end no ancestor = (%d, signals=%d, stderr=%q)", codeSE, seSignals, seErr.String())
	}
}
]==]

return t.spec("c0521 AC3 Go internal/cmd/reap", function(it)
	it(
		"z-nile/go/internal/cmd/reap passes unit tests and black-box ps/lsof parsing, leak decision, option refusal, auto guard, and signaling parity checks",
		function()
			local top = checkout()
			local pkgDir = `{top}/z-nile/go/internal/cmd/reap`
			t.expect(fs.isDir(pkgDir)).toBe(true)

			local hasTest = false
			for _, name in fs.readDir(pkgDir) do
				if string.match(name, "_test%.go$") then
					hasTest = true
					break
				end
			end
			t.expect(hasTest).toBe(true)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0521-reap-cmd`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			local own = runGoTest(godir, env, { "-v", "-count=1", "./internal/cmd/reap" })
			if not own.ok then
				error(`internal/cmd/reap unit tests failed:\n{own.stdout}\n{own.stderr}`, 2)
			end
			t.expect(string.find(own.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)

			fs.writeFile(`{godir}/internal/cmd/reap/c0521_acceptance_test.go`, REAP_ACCEPTANCE_GO)
			local acc =
				runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0521", "./internal/cmd/reap" })
			if not acc.ok then
				error(`internal/cmd/reap acceptance failed:\n{acc.stdout}\n{acc.stderr}`, 2)
			end
			t.expect(string.find(acc.stdout, "--- PASS: TestC0521ReapPureParsingAndMarkers ", 1, true) ~= nil)
				.toBe(true)
			t.expect(
				string.find(acc.stdout, "--- PASS: TestC0521ReapDecideRulesAndCheckOptions ", 1, true) ~= nil
			)
				.toBe(true)
			t.expect(
				string.find(acc.stdout, "--- PASS: TestC0521ReapRunnerAutoGuardAndSignaling ", 1, true) ~= nil
			)
				.toBe(true)
		end
	)
end)
