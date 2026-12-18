package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// d0583: a login the tracker's remote asks for, with no terminal to ask it on, fails at once with what to do, and
// nothing is left running. No test here reaches a network or a real ssh: zn's own git (the host package's fetch, which
// uses the test process's PATH) meets the decoy ssh TestMain puts first on that PATH, and the git of the command zn
// runs in the tracker meets the stub ssh stubSSH puts first on the PATH zn passes it. No test here sends a signal: a
// stub that prompts waits for its folder's `stop` file (or its own cap) and then ends by itself.

// sq is s as one word for /bin/sh.
func sq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// TestALoginThatCannotBeAskedForFailsFast: with no terminal, a tracker origin that needs an ssh login fails at once,
// with what to do, in the command's own fetch and push (new issue) and in zn's own fetch (list); the stub ssh was
// asked through SSH_ASKPASS, never prompted, and nothing is left running.
func TestALoginThatCannotBeAskedForFailsFast(t *testing.T) {
	t.Parallel()
	f, hostDir, _, _ := hostWithEngine(t)
	f.step(t, "list")
	stubs := stubSSH(t, f, sshStub)
	restore := sshOrigin(t, f, hostDir)
	code, errOut := runWithin(t, f, stubs, []string{"new", "issue", "f", "login", "--desc", "x"}, 5*time.Second)
	said := "" // publish's words for the refused push (git's span lines), up to zn's next line
	if i := strings.Index(errOut, "push rejected after"); i >= 0 {
		said, _, _ = strings.Cut(errOut[i:], "\nzn:")
	}
	if code == 0 || !strings.Contains(said, "Permission denied") || !strings.Contains(said, "could not be asked for here") ||
		!strings.Contains(said, "ssh agent") {
		t.Errorf("the command's own fetch and push: exit %d, its words lack what to do: %s", code, errOut)
	}
	if strings.Contains(errOut, "example.invalid") {
		t.Errorf("the command's words name the tracker's address: %s", errOut)
	}
	if n := stubStarts(t, stubs); n == 0 {
		t.Error("no stub ssh ran: the command did not reach a login")
	}
	// zn's own fetch (the origin is the ssh one now): not fatal to list, which works from main as last fetched, but its
	// words say what to do
	restore()
	code, errOut = runWithin(t, f, stubs, []string{"list"}, 5*time.Second)
	if !strings.Contains(errOut, "could not fetch the tracker") || !strings.Contains(errOut, "could not be asked for here") ||
		!strings.Contains(errOut, "ssh agent") {
		t.Errorf("zn's own fetch: exit %d: %s", code, errOut)
	}
	for _, dir := range []string{stubs, filepath.Dir(decoySSHPids)} {
		if _, err := os.Stat(filepath.Join(dir, "prompted")); err == nil {
			t.Errorf("a stub ssh in %s prompted on the terminal instead of asking SSH_ASKPASS", dir)
		}
	}
	assertStubsGone(t, stubs)
}

// TestRunWithinWaitsForASlowRunThatHasNotPrompted: a run past its bound that has not reached its passphrase prompt is
// not failed for its elapsed time. Its first stub ssh sleeps 3 s and is refused without a prompt, so the run takes
// longer than the bound of 1 s.
func TestRunWithinWaitsForASlowRunThatHasNotPrompted(t *testing.T) {
	t.Parallel()
	f, hostDir, _, _ := hostWithEngine(t)
	f.step(t, "list")
	// the first login sleeps 3 s before it is refused; the ones after it are refused at once
	slow := func(dir string) string {
		pids := filepath.Join(dir, "pids")
		return "#!/bin/sh\necho \"start $$\" >> " + sq(pids) + "\n" +
			"n=$(grep -c '^start ' " + sq(pids) + ")\n" +
			"if [ \"$n\" -le 1 ]; then /bin/sleep 3; fi\n" + sshRefuse(dir)
	}
	stubs := stubSSH(t, f, slow)
	defer sshOrigin(t, f, hostDir)()
	start := time.Now()
	code, errOut := runWithin(t, f, stubs, []string{"new", "issue", "f", "login", "--desc", "x"}, time.Second)
	if elapsed := time.Since(start); elapsed < 3*time.Second {
		t.Errorf("the run ended after %v, before its stub had gone past the bound", elapsed)
	}
	if code == 0 {
		t.Errorf("the run succeeded with a refused login: %s", errOut)
	}
	if _, err := os.Stat(filepath.Join(stubs, "prompted")); err == nil {
		t.Error("the stub reached its prompt, which this case does not do")
	}
	if stubStarts(t, stubs) == 0 {
		t.Error("no stub ssh ran: the test did not reach a login")
	}
	assertStubsGone(t, stubs)
}

// TestWaitWithinFailsAPromptedRunQuickly: a run whose stub ssh prompts on every attempt, without asking SSH_ASKPASS
// first (an ssh older than OpenSSH 8.4 ignores SSH_ASKPASS_REQUIRE), is failed once it is past its bound, with the
// prompt's words, and no stub is left running. Only this case reaches the prompted side of the rule: the cases above
// never prompt.
func TestWaitWithinFailsAPromptedRunQuickly(t *testing.T) {
	t.Parallel()
	f, hostDir, _, _ := hostWithEngine(t)
	f.step(t, "list")
	prompting := func(dir string) string {
		return "#!/bin/sh\necho \"start $$\" >> " + sq(filepath.Join(dir, "pids")) + "\n" + sshPromptLoop(dir, 300) + sshRefuse(dir)
	}
	stubs := stubSSH(t, f, prompting)
	defer sshOrigin(t, f, hostDir)()
	_, _, decided, err := waitWithin(f, stubs, []string{"new", "issue", "f", "login", "--desc", "x"}, time.Second, 20*time.Second)
	if err == nil || !strings.Contains(err.Error(), "no one can answer") {
		t.Errorf("a prompted run: want its prompt's failure, got %v", err)
	}
	if decided > 10*time.Second {
		t.Errorf("a prompted run was failed after %v, not at its bound of 1 s", decided)
	}
	if _, serr := os.Stat(filepath.Join(stubs, "prompted")); serr != nil {
		t.Error("the stub never prompted")
	}
	assertStubsGone(t, stubs)
}

// sshOrigin makes the tracker's origin an ssh one for the zn runs that follow (after zn's own fetch, just before the
// command runs); the func it returns restores the hook, and the origin stays the ssh one.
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
// SSH_ASKPASS, else it prompts (sshPromptLoop). It records its start and its end in dir's pids file.
func sshStub(dir string) string {
	return "#!/bin/sh\necho \"start $$\" >> " + sq(filepath.Join(dir, "pids")) + "\n" +
		"if [ \"$SSH_ASKPASS_REQUIRE\" = force ] && [ -n \"$SSH_ASKPASS\" ]; then\n" +
		"  \"$SSH_ASKPASS\" \"Enter passphrase for key '/k': \" </dev/null >/dev/null 2>&1 || {\n" + sshRefuse(dir) + "}\nfi\n" +
		sshPromptLoop(dir, 300) + sshRefuse(dir)
}

// decoySSH is the ssh TestMain puts first on the test process's PATH, which zn's own git meets: sshStub, except that a
// prompt only leaves its `prompted` mark and is refused at once, so a test that is not watching for it never waits.
func decoySSH(dir string) string {
	return "#!/bin/sh\necho \"start $$\" >> " + sq(filepath.Join(dir, "pids")) + "\n" +
		"if [ \"$SSH_ASKPASS_REQUIRE\" = force ] && [ -n \"$SSH_ASKPASS\" ]; then\n" +
		"  \"$SSH_ASKPASS\" \"Enter passphrase for key '/k': \" </dev/null >/dev/null 2>&1\nelse\n" +
		"  touch " + sq(filepath.Join(dir, "prompted")) + "\nfi\n" + sshRefuse(dir)
}

// sshPromptLoop is the part of a stub ssh that stands for ssh's passphrase prompt on a terminal no one answers (it
// prompts again and again): it touches `prompted` in dir, then waits until dir holds `stop` or tries times 0.2 s have
// passed. It never opens /dev/tty, so a test run from a terminal neither prints to it nor waits on it.
func sshPromptLoop(dir string, tries int) string {
	return "touch " + sq(filepath.Join(dir, "prompted")) + "\ni=0\n" +
		"while [ ! -e " + sq(filepath.Join(dir, "stop")) + " ] && [ \"$i\" -lt " + fmt.Sprint(tries) + " ]; do /bin/sleep 0.2; i=$((i+1)); done\n"
}

// sshRefuse ends a stub ssh as a refused login: it records its end in dir's pids file.
func sshRefuse(dir string) string {
	return "echo \"end $$\" >> " + sq(filepath.Join(dir, "pids")) + "\necho 'Permission denied (publickey).' >&2\nexit 255\n"
}

// decoySSHPids is where the decoy ssh records its starts and ends (TestMain).
var decoySSHPids string

// stubSSH writes the stub ssh script makes of its folder first on the PATH zn passes the command it runs in the
// tracker, and returns the folder.
func stubSSH(t *testing.T, f *fake, script func(dir string) string) string {
	t.Helper()
	stubs := resolved(t)
	if err := os.WriteFile(filepath.Join(stubs, "ssh"), []byte(script(stubs)), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, e := range f.d.env {
		if v, ok := strings.CutPrefix(e, "PATH="); ok {
			f.d.env[i] = "PATH=" + stubs + ":" + v
		}
	}
	return stubs
}

// runWithin runs zn bounded (waitWithin, with an outer bound of a minute), and fails the test when the run was failed.
func runWithin(t *testing.T, f *fake, stubs string, args []string, bound time.Duration) (int, string) {
	t.Helper()
	code, errOut, _, err := waitWithin(f, stubs, args, bound, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return code, errOut
}

// waitWithin runs zn with args. It returns an error once the run has gone past bound after a stub ssh prompted for a
// passphrase (the stubs' or the decoy's), or past outer whether one prompted or not; it then touches the stubs' `stop`,
// so each stub that prompts ends and refuses, and waits up to 30 s for the run to end. It also returns how long the run
// had gone when it was failed.
func waitWithin(f *fake, stubs string, args []string, bound, outer time.Duration) (int, string, time.Duration, error) {
	f.out.Reset()
	f.errOut.Reset()
	os.Remove(filepath.Join(stubs, "prompted"))
	os.Remove(filepath.Join(stubs, "stop"))
	markers := []string{filepath.Join(stubs, "prompted"), filepath.Join(filepath.Dir(decoySSHPids), "prompted")}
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
			os.WriteFile(filepath.Join(stubs, "stop"), nil, 0o644)
			errOut := ""
			select {
			case <-done:
				errOut = f.errOut.String()
			case <-time.After(30 * time.Second):
			}
			if asked {
				return 0, errOut, elapsed, fmt.Errorf("zn %v did not end after %v, and its stub had prompted for a passphrase: a prompt no one can answer kept it waiting", args, elapsed.Round(time.Millisecond))
			}
			return 0, errOut, elapsed, fmt.Errorf("zn %v did not end within %v without a prompt", args, elapsed.Round(time.Millisecond))
		}
	}
}

// stubRecord reads a pids file: the pids that started and the ones that ended.
func stubRecord(p string) (started, ended map[string]bool) {
	started, ended = map[string]bool{}, map[string]bool{}
	b, _ := os.ReadFile(p)
	for _, l := range strings.Split(string(b), "\n") {
		if pid, ok := strings.CutPrefix(l, "start "); ok {
			started[pid] = true
		} else if pid, ok := strings.CutPrefix(l, "end "); ok {
			ended[pid] = true
		}
	}
	return started, ended
}

// stubStarts is how many stub ssh processes started in stubs.
func stubStarts(t *testing.T, stubs string) int {
	t.Helper()
	started, _ := stubRecord(filepath.Join(stubs, "pids"))
	return len(started)
}

// assertStubsGone fails the test when a stub ssh (the test's, or the decoy's, which other tests share) that started has
// not ended within 10 s.
func assertStubsGone(t *testing.T, stubs string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for _, p := range []string{filepath.Join(stubs, "pids"), decoySSHPids} {
		for {
			started, ended := stubRecord(p)
			var left []string
			for pid := range started {
				if !ended[pid] {
					left = append(left, pid)
				}
			}
			if len(left) == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Errorf("the stub ssh %v recorded in %s was left running", left, p)
				break
			}
			time.Sleep(20 * time.Millisecond) // f0615 L4: a bounded poll of 20 ms a step
		}
	}
}
