package proc_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/proc"
)

type recordedSignal struct {
	target int
	sig    syscall.Signal
}

func TestSignalAndProbeRefusalsAndDelivery(t *testing.T) {
	t.Parallel()
	var calls []recordedSignal
	rec := func(target int, sig syscall.Signal) error {
		calls = append(calls, recordedSignal{target: target, sig: sig})
		return nil
	}

	for _, bad := range []int{1, 0, -1, -42} {
		calls = nil
		if err := proc.SignalPIDWith(rec, bad, syscall.SIGTERM); !errors.Is(err, proc.ErrInvalidTarget) || len(calls) != 0 {
			t.Fatalf("SignalPIDWith(%d): err=%v calls=%v", bad, err, calls)
		}
		if err := proc.SignalGroupWith(rec, bad, syscall.SIGTERM); !errors.Is(err, proc.ErrInvalidTarget) || len(calls) != 0 {
			t.Fatalf("SignalGroupWith(%d): err=%v calls=%v", bad, err, calls)
		}
		if err := proc.KillGroupWith(rec, bad, time.Millisecond); !errors.Is(err, proc.ErrInvalidTarget) || len(calls) != 0 {
			t.Fatalf("KillGroupWith(%d): err=%v calls=%v", bad, err, calls)
		}
		if err := proc.ProbeGroupWith(rec, bad); !errors.Is(err, proc.ErrInvalidTarget) || len(calls) != 0 {
			t.Fatalf("ProbeGroupWith(%d): err=%v calls=%v", bad, err, calls)
		}
	}

	// Positive > 1 delivery and negation for groups
	calls = nil
	if err := proc.SignalPIDWith(rec, 4242, syscall.SIGTERM); err != nil || len(calls) != 1 || calls[0] != (recordedSignal{4242, syscall.SIGTERM}) {
		t.Fatalf("SignalPIDWith(4242): err=%v calls=%v", err, calls)
	}
	calls = nil
	if err := proc.SignalGroupWith(rec, 4242, syscall.SIGKILL); err != nil || len(calls) != 1 || calls[0] != (recordedSignal{-4242, syscall.SIGKILL}) {
		t.Fatalf("SignalGroupWith(4242): err=%v calls=%v", err, calls)
	}
	calls = nil
	if err := proc.ProbeGroupWith(rec, 4242); err != nil || len(calls) != 1 || calls[0] != (recordedSignal{-4242, 0}) {
		t.Fatalf("ProbeGroupWith(4242): err=%v calls=%v", err, calls)
	}

	// ProbePIDWith refuses <= 0 and allows 1 (liveness probe for PID 1)
	for _, bad := range []int{0, -1, -7} {
		calls = nil
		if err := proc.ProbePIDWith(rec, bad); !errors.Is(err, proc.ErrInvalidTarget) || len(calls) != 0 {
			t.Fatalf("ProbePIDWith(%d): err=%v calls=%v", bad, err, calls)
		}
	}
	calls = nil
	if err := proc.ProbePIDWith(rec, 1); err != nil || len(calls) != 1 || calls[0] != (recordedSignal{1, 0}) {
		t.Fatalf("ProbePIDWith(1): err=%v calls=%v", err, calls)
	}
	calls = nil
	if err := proc.ProbePIDWith(rec, 4242); err != nil || len(calls) != 1 || calls[0] != (recordedSignal{4242, 0}) {
		t.Fatalf("ProbePIDWith(4242): err=%v calls=%v", err, calls)
	}

	// StopOwnGroupWith delivers (0, SIGSTOP) to injected fn
	calls = nil
	if err := proc.StopOwnGroupWith(rec); err != nil || len(calls) != 1 || calls[0] != (recordedSignal{0, syscall.SIGSTOP}) {
		t.Fatalf("StopOwnGroupWith: err=%v calls=%v", err, calls)
	}
}

func TestKillGroupWithSemantics(t *testing.T) {
	t.Parallel()
	// 1. Immediate ESRCH on SIGTERM returns nil without polling or SIGKILL
	var calls []recordedSignal
	esrchImmediate := func(target int, sig syscall.Signal) error {
		calls = append(calls, recordedSignal{target, sig})
		return syscall.ESRCH
	}
	if err := proc.KillGroupWith(esrchImmediate, 4242, 0); err != nil || len(calls) != 1 || calls[0] != (recordedSignal{-4242, syscall.SIGTERM}) {
		t.Fatalf("KillGroupWith immediate ESRCH: err=%v calls=%v", err, calls)
	}

	// 2. Exits during grace poll (ESRCH on second probe) -> no SIGKILL
	calls = nil
	probes := 0
	esrchDuringGrace := func(target int, sig syscall.Signal) error {
		calls = append(calls, recordedSignal{target, sig})
		if sig == 0 {
			probes++
			if probes >= 2 {
				return syscall.ESRCH
			}
		}
		return nil
	}
	if err := proc.KillGroupWith(esrchDuringGrace, 4242, 0); err != nil {
		t.Fatalf("KillGroupWith exit during grace: %v", err)
	}
	if len(calls) < 2 || calls[0] != (recordedSignal{-4242, syscall.SIGTERM}) {
		t.Fatalf("unexpected calls: %v", calls)
	}
	for _, c := range calls {
		if c.sig == syscall.SIGKILL {
			t.Fatalf("unexpected SIGKILL after ESRCH: %v", calls)
		}
	}

	// 3. Survives grace -> sends SIGKILL; ESRCH on SIGKILL returns nil
	calls = nil
	survivesGrace := func(target int, sig syscall.Signal) error {
		calls = append(calls, recordedSignal{target, sig})
		if sig == syscall.SIGKILL {
			return syscall.ESRCH
		}
		return nil
	}
	if err := proc.KillGroupWith(survivesGrace, 4242, 30*time.Millisecond); err != nil {
		t.Fatalf("KillGroupWith SIGKILL ESRCH: %v", err)
	}
	if len(calls) < 2 || calls[0] != (recordedSignal{-4242, syscall.SIGTERM}) || calls[len(calls)-1] != (recordedSignal{-4242, syscall.SIGKILL}) {
		t.Fatalf("unexpected calls for SIGKILL escalation: %v", calls)
	}

	// 4. Non-ESRCH error from SIGKILL is returned
	wantErr := syscall.EPERM
	epermKill := func(target int, sig syscall.Signal) error {
		if sig == syscall.SIGKILL {
			return wantErr
		}
		return nil
	}
	if err := proc.KillGroupWith(epermKill, 4242, 30*time.Millisecond); !errors.Is(err, wantErr) {
		t.Fatalf("KillGroupWith SIGKILL EPERM: got %v, want %v", err, wantErr)
	}
}

func TestSignalAndKillGroupLiveChild(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("/bin/sleep", "30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pgid := cmd.Process.Pid
	waitDone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(waitDone)
	}()
	defer func() {
		_ = proc.SignalGroup(pgid, syscall.SIGKILL)
		<-waitDone
	}()

	if err := proc.ProbePID(pgid); err != nil {
		t.Fatalf("ProbePID(%d): %v", pgid, err)
	}
	if err := proc.ProbeGroup(pgid); err != nil {
		t.Fatalf("ProbeGroup(%d): %v", pgid, err)
	}
	if err := proc.KillGroup(pgid, 200*time.Millisecond); err != nil {
		t.Fatalf("KillGroup(%d): %v", pgid, err)
	}
	<-waitDone
	if err := proc.ProbeGroup(pgid); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("ProbeGroup(%d) after KillGroup: got %v, want ESRCH", pgid, err)
	}
}

func TestLifelineScriptsGuardAndKillGroup(t *testing.T) {
	t.Parallel()
	bounded := proc.BoundedLifelineScript()
	for _, badArg := range []string{"", "abc", "0", "1", "-1", "12x"} {
		cmd := exec.Command("/bin/sh", "-c", bounded, "sh", badArg, "0.01")
		err := cmd.Run()
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 2 {
			t.Fatalf("BoundedLifelineScript(%q): err=%v, want exit 2", badArg, err)
		}
	}

	engTTY := proc.EngineLifelineScript(false)
	engNoTTY := proc.EngineLifelineScript(true)
	child := proc.ChildLifelineScript()
	if strings.Contains(engTTY, "trap '' TTIN TTOU") {
		t.Fatalf("EngineLifelineScript(false) should not ignore TTIN/TTOU: %q", engTTY)
	}
	if !strings.HasPrefix(engNoTTY, "trap '' TTIN TTOU\n") {
		t.Fatalf("EngineLifelineScript(true) should start with TTIN/TTOU trap: %q", engNoTTY)
	}
	for name, s := range map[string]string{"engine(tty)": engTTY, "engine(notty)": engNoTTY, "child": child} {
		if !strings.Contains(s, "pg=$$") || !strings.Contains(s, "-gt 1") {
			t.Fatalf("%s missing pg=$$ / -gt 1 guard: %q", name, s)
		}
		if strings.Contains(s, " 0;") || strings.Contains(s, " 0\n") {
			t.Fatalf("%s targets group 0: %q", name, s)
		}
	}

	// Live pipe-EOF check for EngineLifelineScript
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	cmd := exec.Command("/bin/sh", "-c", engNoTTY, "zn-engine", "/bin/sh", "-c",
		`/bin/sleep 30 & echo $! > "$1.tmp"; mv "$1.tmp" "$1"; wait`, "sh", pidFile)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.ExtraFiles = []*os.File{r}
	if err := cmd.Start(); err != nil {
		_ = r.Close()
		_ = w.Close()
		t.Fatal(err)
	}
	_ = r.Close()
	defer func() {
		_ = w.Close()
		_ = proc.SignalGroup(cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}()

	var childPID int
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if b, rerr := os.ReadFile(pidFile); rerr == nil {
			if p, perr := strconv.Atoi(strings.TrimSpace(string(b))); perr == nil && p > 1 {
				childPID = p
				break
			}
		}
	}
	if childPID == 0 {
		t.Fatal("engine lifeline child never wrote pid")
	}
	_ = w.Close() // close lifeline write end -> group must die
	_ = cmd.Wait()
	dead := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if proc.ProbePID(childPID) != nil {
			dead = true
			break
		}
	}
	if !dead {
		_ = proc.SignalPID(childPID, syscall.SIGKILL)
		t.Fatalf("child %d survived lifeline pipe close", childPID)
	}
}

func TestInspectIsStoppedAndParseLinuxProcStat(t *testing.T) {
	t.Parallel()
	info, ok := proc.Inspect(os.Getpid())
	if !ok || info.PGID <= 1 || info.Stopped {
		t.Fatalf("Inspect(self): ok=%v info=%+v", ok, info)
	}
	if _, ok := proc.Inspect(0); ok {
		t.Fatal("Inspect(0) unexpectedly succeeded")
	}
	if _, ok := proc.Inspect(-1); ok {
		t.Fatal("Inspect(-1) unexpectedly succeeded")
	}

	sleeper := exec.Command("/bin/sleep", "30")
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = proc.SignalPID(sleeper.Process.Pid, syscall.SIGCONT)
		_ = proc.SignalPID(sleeper.Process.Pid, syscall.SIGKILL)
		_ = sleeper.Wait()
	}()
	if err := proc.SignalPID(sleeper.Process.Pid, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	stopped := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if proc.IsStopped(sleeper.Process.Pid) {
			stopped = true
			break
		}
	}
	if !stopped {
		t.Fatal("IsStopped never reported true for SIGSTOPped child")
	}
	if err := proc.SignalPID(sleeper.Process.Pid, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	resumed := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if !proc.IsStopped(sleeper.Process.Pid) {
			resumed = true
			break
		}
	}
	if !resumed {
		t.Fatal("IsStopped stayed true after SIGCONT")
	}

	// ParseLinuxProcStat unit cases
	li, lok := proc.ParseLinuxProcStat("42 (my ) (cmd) T 1 42 42 0 99 0 0")
	if !lok || !li.Stopped || li.PGID != 42 || li.TPGID != 99 {
		t.Fatalf("ParseLinuxProcStat hostile comm: ok=%v info=%+v", lok, li)
	}
	liT, lokT := proc.ParseLinuxProcStat("42 (trace) t 1 17 17 0 23")
	if !lokT || !liT.Stopped || liT.PGID != 17 || liT.TPGID != 23 {
		t.Fatalf("ParseLinuxProcStat lowercase t: ok=%v info=%+v", lokT, liT)
	}
	liS, lokS := proc.ParseLinuxProcStat("42 (sh) S 1 42 42 0 -1")
	if !lokS || liS.Stopped || liS.PGID != 42 || liS.TPGID != -1 {
		t.Fatalf("ParseLinuxProcStat running: ok=%v info=%+v", lokS, liS)
	}
	for _, bad := range []string{"", "42 no-paren", "42 (x) S 1 2", "42 (x) S 1 bad 42 0 1", "42 (x) S 1 42 42 0 bad"} {
		if _, ok := proc.ParseLinuxProcStat(bad); ok {
			t.Fatalf("ParseLinuxProcStat(%q) unexpectedly succeeded", bad)
		}
	}
}

func fenceShPath(t *testing.T) string {
	t.Helper()
	// affected: z-nile/lib/fence.sh
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// affected: z-nile/lib/fence.sh
	p := filepath.Clean(filepath.Join(wd, "..", "..", "..", "lib", "fence.sh"))
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("cannot locate fence.sh at %s: %v", p, err)
	}
	return p
}

func assertOuterSandboxOrSkip(t *testing.T, fenceSh string) bool {
	t.Helper()
	if os.Getenv("PICKMAN_SIGNAL_JAIL") == "" {
		return false
	}
	if os.Getenv("ZN_SIGNAL_JAIL_REQUIRE_LIVE") != "" {
		t.Fatalf("ZN_SIGNAL_JAIL_REQUIRE_LIVE is set, but already running inside PICKMAN_SIGNAL_JAIL=%q", os.Getenv("PICKMAN_SIGNAL_JAIL"))
	}
	out, err := exec.Command("bash", "-c", `source "$1" && pickman_signal_jail --require -- /bin/sh -c 'printf "%s" "$PICKMAN_SIGNAL_JAIL"'`, "_", fenceSh).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "outer-sandbox" {
		t.Fatalf("nested pickman_signal_jail inside outer sandbox failed: err=%v out=%q", err, string(out))
	}
	t.Skip("already inside macOS signal-confining sandbox; fresh-nesting subtests require unjailed Darwin")
	return true
}

func TestSignalJailRefusesFileOnlyOuterSandbox(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only sandbox-exec probe")
	}
	fenceSh := fenceShPath(t)
	if assertOuterSandboxOrSkip(t, fenceSh) {
		return
	}

	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	profile := `(version 1)(allow default)(deny file-write* (literal "/nonexistent-d0603-probe"))`
	cmd := exec.Command(
		"/usr/bin/sandbox-exec",
		"-p", profile,
		"bash", "-c",
		`source "$1" && pickman_signal_jail --require -- /bin/sh -c 'touch "$1"' _ "$2"`,
		"_", fenceSh, marker,
	)
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 1 {
		t.Fatalf("expected exit 1 inside file-only outer sandbox, got err=%v out=%q", err, string(out))
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("command ran despite non-confining file-only outer sandbox")
	}
	if !strings.Contains(string(out), "signal confinement") {
		t.Fatalf("stderr did not mention signal confinement: %q", string(out))
	}

	if proofOut := os.Getenv("ZN_SIGNAL_JAIL_PROOF_OUT"); proofOut != "" {
		if werr := os.WriteFile(proofOut, []byte("refused:file-only-outer-sandbox\n"), 0o644); werr != nil {
			t.Fatalf("write proof marker %s: %v", proofOut, werr)
		}
	}
}

func TestSignalJailLiveConfinement(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only sandbox-exec probe")
	}
	fenceSh := fenceShPath(t)
	if assertOuterSandboxOrSkip(t, fenceSh) {
		return
	}

	dir := t.TempDir()
	outside := exec.Command("bash", "-c", `trap 'echo HIT > "$1/hit"' URG; echo $$ > "$1/pid"; /bin/sleep 20`, "_", dir)
	if err := outside.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = proc.SignalPID(outside.Process.Pid, syscall.SIGKILL)
		_ = outside.Wait()
	}()

	var target string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(filepath.Join(dir, "pid")); err == nil && strings.TrimSpace(string(b)) != "" {
			target = strings.TrimSpace(string(b))
			break
		}
	}
	if target == "" {
		t.Fatal("outside trap process did not start")
	}

	probeScript := filepath.Join("testdata", "signal_probe.sh")
	cmd := exec.Command(
		"bash", "-c",
		`source "$1" && pickman_signal_jail --require -- bash "$2" "$3" "$4"`,
		"_", fenceSh, probeScript, dir, target,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("live confinement probe failed: %v\n%s", err, string(out))
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, "hit")); err == nil {
		t.Fatal("signal escaped sandbox to outside process")
	}
}
