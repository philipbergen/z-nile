package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/proc"
)

// The sixth review round of f0428 step 4 (the narrow verification of round 5): each test names the item it guards.

// sq is s as one word for /bin/sh.
func sq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// helperLine is the shell words that run this test binary's helper test.
func helperLine(helper string) string { return sq(os.Args[0]) + " -test.run=^" + helper + "$" }

// psField returns one inspected field of pid (tpgid, pgid, stat) via proc.Inspect, or "" when the process is gone.
func psField(t *testing.T, field string, pid int) string {
	t.Helper()
	info, ok := proc.Inspect(pid)
	if !ok {
		return ""
	}
	switch field {
	case "pgid":
		return strconv.Itoa(info.PGID)
	case "tpgid":
		return strconv.Itoa(info.TPGID)
	case "stat":
		if info.Stopped {
			return "T"
		}
		return "R"
	default:
		t.Fatalf("unknown psField %q", field)
		return ""
	}
}

func waitState(t *testing.T, pid int, stopped bool, within time.Duration) bool {
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if strings.HasPrefix(psField(t, "stat", pid), "T") == stopped {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// T1: zn started in the background (zn list &, or bg after Ctrl-Z) leaves the terminal with the shell's job and still
// runs the engine.
func TestZnInTheBackgroundLeavesTheTerminal(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd, in := underPtyLine(t, ctx, "set -m; "+helperLine("TestTtyHelper")+" & wait $!", "ZN_TTY_HELPER="+dir, "ZN_TTY_MODE=where")
	defer endPty(t, dir, cmd, in)
	assertKeptTheTerminal(t, dir)
}

// T1: with zn's output a pipe (zn list | less, | fzf), the pager keeps the keyboard: the engine never becomes the
// terminal's foreground group.
func TestOutputToAPipeKeepsTheTerminal(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd, in := underPtyLine(t, ctx, helperLine("TestTtyHelper")+" | cat", "ZN_TTY_HELPER="+dir, "ZN_TTY_MODE=where")
	defer endPty(t, dir, cmd, in)
	assertKeptTheTerminal(t, dir)
}

// T1: a terminal on zn's standard input that is not zn's controlling terminal runs the engine as with no terminal,
// instead of failing to start it (the noexec message).
func TestATerminalThatIsNotZnsOwnRunsTheEngine(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd, in := underPty(t, ctx, "TestTtyHelper", "ZN_TTY_HELPER="+dir, "ZN_TTY_MODE=nosess")
	defer endPty(t, dir, cmd, in)
	assertKeptTheTerminal(t, dir)
}

func assertKeptTheTerminal(t *testing.T, dir string) {
	t.Helper()
	if !waitFor(t, filepath.Join(dir, "code"), 30*time.Second) {
		t.Fatalf("zn did not return (engine %s)", psState(pidIn(t, filepath.Join(dir, "engine"))))
	}
	if code, _ := os.ReadFile(filepath.Join(dir, "code")); !strings.HasPrefix(string(code), "0 ") || strings.Count(strings.TrimSpace(string(code)), " ") != 1 {
		t.Errorf("code %q, want 0 and no error", code)
	}
	where := strings.Fields(readFile(t, filepath.Join(dir, "where")))
	if len(where) != 2 || where[0] == where[1] {
		t.Errorf("the engine's group took the terminal (terminal's group, engine's group): %v", where)
	}
}

// T2, T6: Ctrl-Z on a real terminal stops the engine and zn, and the terminal goes back to zn's group (so the shell
// gets its job back); a CONT to zn's group gives the terminal to the engine again and the command goes on.
func TestCtrlZWithATerminal(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd, in := underPty(t, ctx, "TestTtyHelper", "ZN_TTY_HELPER="+dir, "ZN_TTY_MODE=stop")
	defer endPty(t, dir, cmd, in)
	if !waitFor(t, filepath.Join(dir, "ready"), 30*time.Second) {
		t.Fatal("the engine never started")
	}
	zn, engine := pidIn(t, filepath.Join(dir, "zn")), pidIn(t, filepath.Join(dir, "engine"))
	znGroup, engineGroup := psField(t, "pgid", zn), psField(t, "pgid", engine)
	if got := psField(t, "tpgid", zn); got != engineGroup {
		t.Fatalf("while running, the terminal's group is %s, want the engine's %s", got, engineGroup)
	}
	io.WriteString(in, "\x1a")
	for _, pid := range []int{engine, zn} {
		if !waitState(t, pid, true, 10*time.Second) {
			t.Fatalf("pid %d is %q after Ctrl-Z, want stopped", pid, psState(pid))
		}
	}
	if got := psField(t, "tpgid", zn); got != znGroup {
		t.Errorf("after Ctrl-Z the terminal's group is %s, want zn's %s", got, znGroup)
	}
	_ = proc.SignalGroup(zn, syscall.SIGCONT) // fg: the shell continues zn's group
	if !waitState(t, engine, false, 10*time.Second) {
		t.Fatalf("the engine is %q after CONT", psState(engine))
	}
	if got := psField(t, "tpgid", zn); got != engineGroup {
		t.Errorf("after CONT the terminal's group is %s, want the engine's %s", got, engineGroup)
	}
	os.WriteFile(filepath.Join(dir, "go"), nil, 0o644)
	if !waitFor(t, filepath.Join(dir, "code"), 10*time.Second) {
		t.Fatalf("zn did not return after CONT (engine %s, zn %s)", psState(engine), psState(zn))
	}
	if code := readFile(t, filepath.Join(dir, "code")); strings.TrimSpace(code) != "0 fg" {
		t.Errorf("code %q, want 0 and the terminal back", code)
	}
}

// T1, T6: Ctrl-Z, then bg: the job-control shell takes the terminal back when zn's job stops and keeps it when it
// continues the job in the background, so zn never gives the terminal to the engine from the background.
func TestBgAfterCtrlZLeavesTheTerminalWithTheShell(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	// an interactive shell (a non-interactive one, even with set -m, never sees its job stop), with no start-up file
	inner := "echo $$ > " + sq(dir+"/shell") + "; " + helperLine("TestTtyHelper") + "; echo stopped > " + sq(dir+"/stopped") + "; bg; wait"
	cmd, in := underPtyLine(t, ctx, "exec /bin/sh -i -c "+sq(inner), "ENV=", "HISTFILE=/dev/null", "ZN_TTY_HELPER="+dir, "ZN_TTY_MODE=stop")
	defer endPty(t, dir, cmd, in)
	if !waitFor(t, filepath.Join(dir, "ready"), 30*time.Second) {
		t.Fatal("the engine never started")
	}
	zn, engine, shell := pidIn(t, filepath.Join(dir, "zn")), pidIn(t, filepath.Join(dir, "engine")), pidIn(t, filepath.Join(dir, "shell"))
	io.WriteString(in, "\x1a")
	// the shell goes on to its next command only once its job (zn's group) stopped; then bg continues it at once
	if !waitFor(t, filepath.Join(dir, "stopped"), 10*time.Second) {
		t.Fatalf("zn's job never stopped (zn %s, engine %s)", psState(zn), psState(engine))
	}
	if !waitState(t, engine, false, 10*time.Second) { // the shell's bg continues zn, and zn the engine
		t.Fatalf("the engine is %q after bg (zn %s)", psState(engine), psState(zn))
	}
	if got, want := psField(t, "tpgid", shell), psField(t, "pgid", shell); got == "" || want == "" || got != want {
		t.Errorf("after bg the terminal's group is %q, want the shell's %q (engine's %q)", got, want, psField(t, "pgid", engine))
	}
	os.WriteFile(filepath.Join(dir, "go"), nil, 0o644)
	if !waitFor(t, filepath.Join(dir, "code"), 10*time.Second) {
		t.Fatalf("zn did not return (engine %s, zn %s)", psState(engine), psState(zn))
	}
	if code := strings.TrimSpace(readFile(t, filepath.Join(dir, "code"))); code != "0 bg" {
		t.Errorf("code %q, want 0, in the background", code)
	}
}

// T4: an engine runner that cannot start after it made itself the terminal's foreground group gives the terminal back.
func TestAnEngineThatCannotStartGivesTheTerminalBack(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd, in := underPty(t, ctx, "TestTtyHelper", "ZN_TTY_HELPER="+dir, "ZN_TTY_MODE=nostart")
	defer endPty(t, dir, cmd, in)
	if !waitFor(t, filepath.Join(dir, "code"), 30*time.Second) {
		t.Fatal("zn did not return")
	}
	if code := readFile(t, filepath.Join(dir, "code")); !strings.HasPrefix(code, "0 fg ") || !strings.Contains(code, "could not be started") {
		t.Errorf("code %q, want not started and the terminal back", code)
	}
}

// T5: with a terminal the engine is the foreground group, and it starts with TTIN and TTOU at their defaults, even when
// zn was started with them ignored.
func TestTheEngineStartsWithTerminalSignalsAtTheirDefaults(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd, in := underPty(t, ctx, "TestTtyHelper", "ZN_TTY_HELPER="+dir, "ZN_TTY_MODE=sigs")
	defer endPty(t, dir, cmd, in)
	if !waitFor(t, filepath.Join(dir, "code"), 30*time.Second) {
		t.Fatal("zn did not return")
	}
	if got := strings.TrimSpace(readFile(t, filepath.Join(dir, "sigs"))); got != "ttin=false ttou=false" {
		t.Errorf("the engine's terminal signals ignored: %q", got)
	}
}

// T6: a signal sent to zn while it waits for the engine's output after the engine ended (a program the engine left
// running holds it) is passed to the engine's group, not dropped; a TSTP stops nothing there (an orphaned group).
func TestASignalAfterTheEngineEndedIsPassedOn(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	helper := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLeftoverHelper$")
	helper.Env = append(os.Environ(), "ZN_LEFTOVER_HELPER="+dir)
	helper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if pg := pidIn(t, filepath.Join(dir, "group")); pg > 1 && pg != syscall.Getpgrp() {
			_ = proc.SignalGroup(pg, syscall.SIGKILL)
		}
		helper.Process.Kill()
		helper.Wait()
	}()
	if !waitFor(t, filepath.Join(dir, "ready"), 20*time.Second) {
		t.Fatal("the engine never ended")
	}
	// a TSTP then stops nothing: the engine's group is orphaned once its runner ended
	helper.Process.Signal(syscall.SIGTSTP)
	if leftover := pidIn(t, filepath.Join(dir, "leftover")); waitState(t, leftover, true, 300*time.Millisecond) {
		_ = proc.SignalPID(leftover, syscall.SIGCONT)
		t.Error("a TSTP sent to zn after the engine ended stopped what the engine left running")
	}
	helper.Process.Signal(syscall.SIGTERM)
	if !waitFor(t, filepath.Join(dir, "term"), 5*time.Second) {
		t.Error("the TERM sent to zn after the engine ended never reached what the engine left running")
	}
}

// TestLeftoverHelper is the zn TestASignalAfterTheEngineEndedIsPassedOn signals: its engine ends at once and leaves a
// program running that holds its output, and that says when the engine's runner is gone.
func TestLeftoverHelper(t *testing.T) {
	dir := os.Getenv("ZN_LEFTOVER_HELPER")
	if dir == "" {
		t.Skip("run by TestASignalAfterTheEngineEndedIsPassedOn")
	}
	p := filepath.Join(dir, "engine.sh")
	leftover := "echo $$ > " + sq(dir+"/leftover") + "; trap 'echo got > " + sq(dir+"/term") + "; exit 0' TERM; " +
		"while kill -0 \"$1\" 2>/dev/null; do /bin/sleep 0.02; done; echo ready > " + sq(dir+"/ready") + "; while :; do /bin/sleep 0.05; done"
	os.WriteFile(p, []byte("#!/bin/sh\n/usr/bin/perl -e 'print getpgrp(), \"\\n\"' > "+sq(dir+"/group")+"\n/bin/sh -c "+sq(leftover)+" leftover $PPID &\nexit 0\n"), 0o755)
	runChild(p, []string{p}, []string{"PATH=/usr/bin:/bin"}, io.Discard, io.Discard)
}

// T3: with no terminal, a login the tracker's remote asks for (ssh's passphrase prompt, which prompts again and again
// on a terminal it cannot read) fails at once, with what to do, in the engine's fetch and push and in zn's own fetch;
// nothing is left running. One fixture for both; zn's own git meets the decoy folder's stub (TestMain).
func TestALoginThatCannotBeAskedForFailsFast(t *testing.T) {
	t.Parallel()
	f, hostDir, _, _ := hostWithEngine(t)
	f.step(t, "list")
	pids := stubSSH(t, f)
	origHook := f.d.onHostNative
	f.d.onHostNative = func(dir string, env []string) {
		if origHook != nil {
			origHook(dir, env)
		}
		gitOut(t, filepath.Join(hostDir, ".trackers"), "remote", "set-url", "origin", "git@example.invalid:o/tracker.git")
	}
	code, errOut := runWithin(t, f, pids, []string{"new", "issue", "f", "login", "--desc", "x"})
	engineSaid := false // the engine's message (git's words span lines) up to zn's next line
	if i := strings.Index(errOut, "push rejected after"); i >= 0 {
		said, _, _ := strings.Cut(errOut[i:], "\nzn:")
		engineSaid = strings.Contains(said, "Permission denied") && strings.Contains(said, "could not be asked for here")
	}
	if code == 0 || !engineSaid {
		t.Errorf("the engine: exit %d, its words lack what to do: %s", code, errOut)
	}
	// zn's own fetch (the origin is the ssh one now): not fatal to list, which works from main as last fetched, but
	// its words say what to do
	f.d.onHostNative = origHook
	code, errOut = runWithin(t, f, pids, []string{"list"})
	if !strings.Contains(errOut, "could not be asked for here") || !strings.Contains(errOut, "ssh agent") {
		t.Errorf("zn's own fetch: exit %d: %s", code, errOut)
	}
	assertStubsGone(t, pids)
}

// TestRunWithinWaitsForASlowRunThatHasNotPrompted: a run past withinBound that has not reached its passphrase prompt is
// not failed for its elapsed time. Its first stub ssh sleeps 3 s and is refused without a prompt, so the run takes
// longer than the bound.
func TestRunWithinWaitsForASlowRunThatHasNotPrompted(t *testing.T) {
	withinBound = time.Second
	t.Cleanup(func() { withinBound = 30 * time.Second })
	f, hostDir, _, _ := hostWithEngine(t)
	f.step(t, "list")
	pids := stubSSH(t, f)
	stubs := filepath.Dir(pids[0])
	defer sshOrigin(t, f, hostDir)()
	// the first login sleeps 3 s before it is refused; the ones after it are refused at once
	slow := "#!/bin/sh\necho $$ >> " + sq(pids[0]) + "\n" +
		"n=$(wc -l < " + sq(pids[0]) + " | tr -d ' ')\n" +
		"if [ \"$n\" -le 1 ]; then /bin/sleep 3; fi\n" +
		"echo 'Permission denied (publickey).' >&2\nexit 255\n"
	os.WriteFile(filepath.Join(stubs, "ssh"), []byte(slow), 0o755)
	start := time.Now()
	code, errOut := runWithin(t, f, pids, []string{"new", "issue", "f", "login", "--desc", "x"})
	if elapsed := time.Since(start); elapsed < 3*time.Second {
		t.Errorf("the run ended after %v, before its stub had gone past the bound", elapsed)
	}
	if code == 0 {
		t.Errorf("the run succeeded with a refused login: %s", errOut)
	}
	if _, err := os.Stat(filepath.Join(stubs, "prompted")); err == nil {
		t.Error("the stub reached its prompt, which this case does not do")
	}
	assertStubsGone(t, pids)
}

// TestWaitWithinFailsAPromptedRunQuickly: a run whose stub ssh prompts on every attempt, without asking SSH_ASKPASS
// first, is failed once it is past the bound, with the prompt's words, and no stub is left running. Only this case
// reaches the prompted side of the rule: the cases above never prompt.
func TestWaitWithinFailsAPromptedRunQuickly(t *testing.T) {
	t.Parallel()
	f, hostDir, _, _ := hostWithEngine(t)
	f.step(t, "list")
	pids := stubSSH(t, f)
	stubs := filepath.Dir(pids[0])
	defer sshOrigin(t, f, hostDir)()
	prompting := "#!/bin/sh\necho $$ >> " + sq(pids[0]) + "\n" + sshPromptLoop(pids[0]) +
		"echo 'Permission denied (publickey).' >&2\nexit 255\n"
	os.WriteFile(filepath.Join(stubs, "ssh"), []byte(prompting), 0o755)
	_, _, decided, err := waitWithin(f, pids, []string{"new", "issue", "f", "login", "--desc", "x"}, time.Second, 20*time.Second)
	if err == nil || !strings.Contains(err.Error(), "no one can answer") {
		t.Errorf("a prompted run: want its prompt's failure, got %v", err)
	}
	if decided > 10*time.Second {
		t.Errorf("a prompted run was failed after %v, not at its bound of 1 s", decided)
	}
	assertStubsGone(t, pids)
}

// sshOrigin makes the tracker's origin an ssh one for the zn runs that follow; the func it returns restores the hook.
func sshOrigin(t *testing.T, f *fake, hostDir string) func() {
	origHook := f.d.onHostNative
	f.d.onHostNative = func(dir string, env []string) {
		if origHook != nil {
			origHook(dir, env)
		}
		gitOut(t, filepath.Join(hostDir, ".trackers"), "remote", "set-url", "origin", "git@example.invalid:o/tracker.git")
	}
	return func() { f.d.onHostNative = origHook }
}

// sshStub is an ssh that does what ssh does for a key with a passphrase: with SSH_ASKPASS_REQUIRE=force it asks
// SSH_ASKPASS, else it prompts on /dev/tty and, when that cannot be read, prompts again (readpassphrase). It appends
// its pid to pids. TestMain puts one in the decoy folder first on the process's PATH (zn's own git), so no test ever
// runs a real ssh. Just before its /dev/tty loop it touches `prompted` beside its pids file.
func sshStub(pids string) string {
	return "#!/bin/sh\necho $$ >> " + sq(pids) + "\n" +
		"if [ \"$SSH_ASKPASS_REQUIRE\" = force ] && [ -n \"$SSH_ASKPASS\" ]; then\n" +
		"  \"$SSH_ASKPASS\" \"Enter passphrase for key '/k': \" </dev/null >/dev/null 2>&1 || { echo 'Permission denied (publickey).' >&2; exit 255; }\nfi\n" +
		sshPromptLoop(pids) +
		"echo 'Permission denied (publickey).' >&2\nexit 255\n"
}

// sshPromptLoop is the part of a stub ssh that asks for the passphrase on /dev/tty: it touches `prompted` beside the
// pids file first, then prompts until it can read an answer (never, with no terminal).
func sshPromptLoop(pids string) string {
	return "trap '' TTIN TTOU\ntouch " + sq(filepath.Join(filepath.Dir(pids), "prompted")) + "\n" +
		"while :; do\n  printf \"Enter passphrase for key '/k': \" >/dev/tty 2>/dev/null\n  read -r p </dev/tty 2>/dev/null && break\n  /bin/sleep 0.2\ndone\n"
}

// decoySSHPids is where the decoy folder's stub ssh records its pids (TestMain).
var decoySSHPids string

// stubSSH puts the stub ssh first on the PATH zn passes the engine and returns the files the stubs record their pids
// in (the engine's, then zn's own: the decoy's).
func stubSSH(t *testing.T, f *fake) []string {
	t.Helper()
	stubs := resolved(t)
	pids := filepath.Join(stubs, "pids")
	os.WriteFile(filepath.Join(stubs, "ssh"), []byte(sshStub(pids)), 0o755)
	for i, e := range f.d.env {
		if v, ok := strings.CutPrefix(e, "PATH="); ok {
			f.d.env[i] = "PATH=" + stubs + ":" + v
		}
	}
	return []string{pids, decoySSHPids}
}

// withinBound is how long a run whose stub ssh has prompted for a passphrase may go before runWithin fails it, and
// withinOuter the longest any run may go. The outer bound is also cut to leave room for the kill pass before the
// test binary's own timeout (withinDeadline).
var (
	withinBound = 30 * time.Second
	withinOuter = 8 * time.Minute
)

// withinDeadline is the outer bound for a test: withinOuter, or less when the test binary's timeout comes sooner.
func withinDeadline(t *testing.T) time.Duration {
	outer := withinOuter
	if d, ok := t.Deadline(); ok {
		if left := time.Until(d) - 30*time.Second; left < outer {
			outer = left
		}
	}
	return outer
}

// runWithin runs zn bounded (waitWithin), and fails the test when the run was failed.
func runWithin(t *testing.T, f *fake, pids []string, args []string) (int, string) {
	t.Helper()
	code, errOut, _, err := waitWithin(f, pids, args, withinBound, withinDeadline(t))
	if err != nil {
		t.Fatal(err)
	}
	return code, errOut
}

// waitWithin runs zn with args. It returns an error, after killing the stub ssh processes, once the run has gone past
// bound after its stub ssh prompted for a passphrase, or past outer whether it prompted or not.
// It also returns how long the run had gone when it was failed (not counting the kill pass).
func waitWithin(f *fake, pids []string, args []string, bound, outer time.Duration) (int, string, time.Duration, error) {
	f.out.Reset()
	f.errOut.Reset()
	markers := make([]string, 0, len(pids))
	for _, p := range pids {
		m := filepath.Join(filepath.Dir(p), "prompted")
		os.Remove(m)
		markers = append(markers, m)
	}
	done := make(chan int, 1)
	go func() { done <- run(args, f.d) }()
	start := time.Now()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case code := <-done:
			return code, f.errOut.String(), 0, nil
		case <-tick.C:
			elapsed := time.Since(start)
			asked := false
			for _, m := range markers {
				if _, err := os.Stat(m); err == nil {
					asked = true
				}
			}
			if !(asked && elapsed >= bound) && elapsed < outer {
				continue
			}
			killStubs(pids, done)
			if asked {
				return 0, f.errOut.String(), elapsed, fmt.Errorf("zn %v did not end after %v, and its stub had prompted for a passphrase: a prompt no one can answer kept it waiting", args, elapsed.Round(time.Millisecond))
			}
			return 0, f.errOut.String(), elapsed, fmt.Errorf("zn %v did not end within %v without a prompt", args, elapsed.Round(time.Millisecond))
		}
	}
}

// killStubs kills each stub ssh process once it is recorded, re-reading the pid files every 100 ms, until the run ends
// or 30 s pass: a refused login is retried by zn, and each retry starts a stub.
func killStubs(pids []string, done <-chan int) {
	killed := map[int]bool{}
	limit := time.After(30 * time.Second)
	for {
		for _, p := range pids {
			b, _ := os.ReadFile(p)
			for _, l := range strings.Fields(string(b)) {
				if pid, _ := strconv.Atoi(l); pid > 1 && !killed[pid] {
					killed[pid] = true
					killPid(pid)
				}
			}
		}
		select {
		case <-done:
			return
		case <-limit:
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func assertStubsGone(t *testing.T, pids []string) {
	t.Helper()
	ran := 0
	for _, p := range pids {
		b, _ := os.ReadFile(p)
		for _, l := range strings.Fields(string(b)) {
			ran++
			if pid, _ := strconv.Atoi(l); pid > 1 && !gone(pid) {
				killPid(pid)
				t.Errorf("the stub ssh %d was left running", pid)
			}
		}
	}
	if ran == 0 {
		t.Error("no stub ssh ran: the test did not reach a login")
	}
}

// T3: with no terminal, runChild itself turns every login prompt off in the engine's environment (enterTracker does
// too, for zn's own decision), and marks it, so the engine's words for a refused login say what to do.
func TestWithNoTerminalTheEngineCannotPrompt(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	p := script(t, "echo $$ > "+sq(dir+"/group")+"\nenv > "+sq(dir+"/env")+"\n")
	if r := runBounded(t, p, io.Discard, io.Discard, filepath.Join(dir, "group"), 10*time.Second, nil); r.err != nil || r.code != 0 {
		t.Fatalf("code %d, err %v", r.code, r.err)
	}
	env := "\n" + readFile(t, filepath.Join(dir, "env"))
	for _, want := range []string{"\nGIT_TERMINAL_PROMPT=0\n", "\nSSH_ASKPASS_REQUIRE=force\n", "\nSSH_ASKPASS=/", "\nZN_NO_TERMINAL=1\n"} {
		if !strings.Contains(env, want) {
			t.Errorf("the engine's environment lacks %q:%s", strings.TrimSpace(want), env)
		}
	}
}
