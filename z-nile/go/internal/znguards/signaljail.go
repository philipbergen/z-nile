package znguards

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// signalJailEnv returns a clean environment with ZN_LIVE=off and ZN_TEST_POOL=off and prependBin first on PATH.
func signalJailEnv(prependBin string) []string {
	var out []string
	curPath := os.Getenv("PATH")
	if curPath == "" {
		curPath = "/usr/bin:/bin"
	}
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") ||
			strings.HasPrefix(kv, "ZN_LIVE=") ||
			strings.HasPrefix(kv, "ZN_TEST_POOL=") {
			continue
		}
		out = append(out, kv)
	}
	newPath := curPath
	if prependBin != "" {
		newPath = prependBin + string(os.PathListSeparator) + curPath
	}
	return append(out, "PATH="+newPath, "ZN_LIVE=off", "ZN_TEST_POOL=off")
}

func runBash(cwd, script string, env []string, args ...string) (stdout, stderr string, code int) {
	allArgs := append([]string{"-c", script, "_"}, args...)
	cmd := exec.Command("bash", allArgs...)
	cmd.Dir = cwd
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		} else {
			code = 1
		}
	}
	return outBuf.String(), errBuf.String(), code
}

// CheckSignalJail exercises pickman_signal_jail in z-nile/lib/fence.sh inside temp fixtures (ZN_LIVE=off,
// ZN_TEST_POOL=off, fake uname, fake lune — zero real Lune invocations).
func CheckSignalJail(repoRoot string) []string {
	fenceSh := filepath.Join(repoRoot, "z-nile", "lib", "fence.sh")
	fenceRaw, err := os.ReadFile(fenceSh)
	if err != nil {
		return []string{fmt.Sprintf("signal-jail: read fence.sh: %v", err)}
	}
	tmp, err := os.MkdirTemp("", "znguards-signaljail-*")
	if err != nil {
		return []string{fmt.Sprintf("signal-jail: mkdtemp: %v", err)}
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	var problems []string
	baseEnv := signalJailEnv("")

	// 1. Invalid flags and missing command must exit 2.
	_, stderr, code := runBash(tmp, `source "$1" && pickman_signal_jail --require`, baseEnv, fenceSh)
	if code != 2 || !strings.Contains(stderr, "pickman_signal_jail") {
		problems = append(problems, fmt.Sprintf("signal-jail: missing command exited %d (want 2), stderr=%q", code, stderr))
	}
	_, stderr, code = runBash(tmp, `source "$1" && pickman_signal_jail --bogus-flag -- /usr/bin/true`, baseEnv, fenceSh)
	if code != 2 || !strings.Contains(stderr, "pickman_signal_jail") {
		problems = append(problems, fmt.Sprintf("signal-jail: unknown flag exited %d (want 2), stderr=%q", code, stderr))
	}

	// 2. Non-macOS (fake uname Linux): --require refuses without running; without --require runs with PICKMAN_SIGNAL_JAIL=none.
	fakeUnameBin := filepath.Join(tmp, "fake-uname")
	if err := os.MkdirAll(fakeUnameBin, 0o755); err != nil {
		return []string{fmt.Sprintf("signal-jail: mkdir fake-uname: %v", err)}
	}
	if err := os.WriteFile(filepath.Join(fakeUnameBin, "uname"), []byte("#!/bin/sh\necho Linux\n"), 0o755); err != nil {
		return []string{fmt.Sprintf("signal-jail: write fake uname: %v", err)}
	}
	linuxEnv := signalJailEnv(fakeUnameBin)
	marker := filepath.Join(tmp, "nonmacos-ran")
	_, stderr, code = runBash(tmp, `source "$1" && pickman_signal_jail --require -- /bin/sh -c 'touch "$1"' _ "$2"`, linuxEnv, fenceSh, marker)
	if code == 0 || !strings.Contains(stderr, "signal confinement") {
		problems = append(problems, fmt.Sprintf("signal-jail: non-macOS --require exited %d, stderr=%q", code, stderr))
	}
	if isFile(marker) {
		problems = append(problems, "signal-jail: non-macOS --require executed command")
	}
	stdout, stderr, code := runBash(tmp, `source "$1" && pickman_signal_jail -- /bin/sh -c 'printf "%s" "$PICKMAN_SIGNAL_JAIL"'`, linuxEnv, fenceSh)
	if code != 0 || stdout != "none" || !strings.Contains(stderr, "static AST check") {
		problems = append(problems, fmt.Sprintf("signal-jail: non-macOS fallback code=%d stdout=%q stderr=%q", code, stdout, stderr))
	}

	// macOS-only sandbox-exec and delegation checks.
	if runtime.GOOS != "darwin" {
		return problems
	}

	// 3. Single-level macOS invocation reports sandbox-exec or outer-sandbox.
	stdout, stderr, code = runBash(tmp, `source "$1" && pickman_signal_jail --require -- /bin/sh -c 'printf "%s" "$PICKMAN_SIGNAL_JAIL"'`, baseEnv, fenceSh)
	if code != 0 || (stdout != "sandbox-exec" && stdout != "outer-sandbox") {
		problems = append(problems, fmt.Sprintf("signal-jail: single-level macOS code=%d stdout=%q stderr=%q", code, stdout, stderr))
	}

	// 4. Deterministic nested invocation: inner pickman_signal_jail --require MUST report outer-sandbox.
	stdout, stderr, code = runBash(tmp, `source "$1" && pickman_signal_jail --require -- bash -c 'source "$1" && pickman_signal_jail --require -- /bin/sh -c "printf %s \"\$PICKMAN_SIGNAL_JAIL\""' _ "$1"`, baseEnv, fenceSh)
	if code != 0 || stdout != "outer-sandbox" {
		problems = append(problems, fmt.Sprintf("signal-jail: nested macOS want outer-sandbox, got code=%d stdout=%q stderr=%q", code, stdout, stderr))
	}

	// 5. All 8 delegation-guard cases with fake lune.
	delegate := filepath.Join(tmp, "delegate")
	home := filepath.Join(delegate, "z-nile")
	sibling := filepath.Join(delegate, "pickman")
	for _, d := range []string{
		filepath.Join(home, "lib"),
		filepath.Join(home, "tests", "lib"),
		filepath.Join(sibling, "tests"),
		filepath.Join(delegate, "bin"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return []string{fmt.Sprintf("signal-jail: mkdir %s: %v", d, err)}
		}
	}
	copiedFence := filepath.Join(home, "lib", "fence.sh")
	if err := os.WriteFile(copiedFence, fenceRaw, 0o644); err != nil {
		return []string{fmt.Sprintf("signal-jail: copy fence.sh: %v", err)}
	}
	luneMarker := filepath.Join(delegate, "lune-ran")
	fakeLune := fmt.Sprintf("#!/bin/sh\necho \"$PICKMAN_SIGNAL_JAIL\" > %q\nexit 0\n", luneMarker)
	if err := os.WriteFile(filepath.Join(delegate, "bin", "lune"), []byte(fakeLune), 0o755); err != nil {
		return []string{fmt.Sprintf("signal-jail: write fake lune: %v", err)}
	}
	delEnv := signalJailEnv(filepath.Join(delegate, "bin"))

	goodFence := "--!strict\nlocal _a = \"(deny signal (with no-log))\"\nlocal _b = \"(allow signal (target same-sandbox))\"\nreturn {}\n"
	badFence := "--!strict\nreturn {}\n"
	goodRun := "--!strict\n" + "req" + "uire(\"./lib/fence\").enter()\n"
	badRun := "--!strict\nreturn {}\n"
	goodSibling := "--!strict\nreturn " + "req" + "uire(\"../../z-nile/tests/run\")\n"
	badSibling := "--!strict\nreturn {}\n"

	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			problems = append(problems, fmt.Sprintf("signal-jail: write %s: %v", p, err))
		}
	}
	runIn := func(cwd, cmdArgs string) (int, string, bool) {
		_ = os.Remove(luneMarker)
		_, se, c := runBash(cwd, fmt.Sprintf(`source "$1" && pickman_signal_jail --require -- %s`, cmdArgs), delEnv, copiedFence)
		return c, se, isFile(luneMarker)
	}

	// Case 1: missing signal rule in fence.luau -> refused
	write(filepath.Join(home, "tests", "lib", "fence.luau"), badFence)
	write(filepath.Join(home, "tests", "run.luau"), goodRun)
	if c, _, ran := runIn(home, "lune run tests/run -- tests/x.spec.luau"); c == 0 || ran {
		problems = append(problems, fmt.Sprintf("signal-jail: case 1 (missing signal rule) code=%d ran=%v", c, ran))
	}

	// Case 2: missing enter() in run.luau -> refused
	write(filepath.Join(home, "tests", "lib", "fence.luau"), goodFence)
	write(filepath.Join(home, "tests", "run.luau"), badRun)
	if c, _, ran := runIn(home, "lune run tests/run -- tests/x.spec.luau"); c == 0 || ran {
		problems = append(problems, fmt.Sprintf("signal-jail: case 2 (missing enter) code=%d ran=%v", c, ran))
	}

	// Case 3: peeled env flag (-u) -> refused
	write(filepath.Join(home, "tests", "run.luau"), goodRun)
	if c, _, ran := runIn(home, "env -u ZN_FOO lune run tests/run -- tests/x.spec.luau"); c == 0 || ran {
		problems = append(problems, fmt.Sprintf("signal-jail: case 3 (env -u) code=%d ran=%v", c, ran))
	}

	// Case 4: peeled PICKMAN_TEST_FENCE=... -> refused
	if c, _, ran := runIn(home, "env PICKMAN_TEST_FENCE=/tmp lune run tests/run -- tests/x.spec.luau"); c == 0 || ran {
		problems = append(problems, fmt.Sprintf("signal-jail: case 4 (PICKMAN_TEST_FENCE) code=%d ran=%v", c, ran))
	}

	// Case 5: intact bare lune run tests/run -> allowed
	if c, se, ran := runIn(home, "lune run tests/run -- tests/x.spec.luau"); c != 0 || !ran {
		problems = append(problems, fmt.Sprintf("signal-jail: case 5 (bare intact) code=%d ran=%v stderr=%q", c, ran, se))
	}

	// Case 6: intact env-prefixed -> allowed
	if c, se, ran := runIn(home, "env ZN_LUAU_SPECS=run lune run tests/run -- tests/x.spec.luau"); c != 0 || !ran {
		problems = append(problems, fmt.Sprintf("signal-jail: case 6 (env intact) code=%d ran=%v stderr=%q", c, ran, se))
	}

	// Case 7: sibling home missing forwarding -> refused
	write(filepath.Join(sibling, "tests", "run.luau"), badSibling)
	if c, _, ran := runIn(sibling, "lune run tests/run -- tests/x.spec.luau"); c == 0 || ran {
		problems = append(problems, fmt.Sprintf("signal-jail: case 7 (bad sibling) code=%d ran=%v", c, ran))
	}

	// Case 8: intact sibling home -> allowed
	write(filepath.Join(sibling, "tests", "run.luau"), goodSibling)
	if c, se, ran := runIn(sibling, "lune run tests/run -- tests/x.spec.luau"); c != 0 || !ran {
		problems = append(problems, fmt.Sprintf("signal-jail: case 8 (good sibling) code=%d ran=%v stderr=%q", c, ran, se))
	}

	return problems
}
