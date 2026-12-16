// f0615 AC6: cmd/gobudget, driven by a stand-in `go` first on PATH that prints canned `go test -json` streams (no real
// suite runs, nothing sleeps): it warms the build, stops at the first attempt within budget, runs at most --attempts,
// names the slowest packages by elapsed and every failing package, waits for the load only as its flags say, passes
// -exec <self> --wrap with --cpu, and exits 0, 1 or 2. The one real run (through --cpu and --wrap) is check.sh's AC5.
package f0615

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const standInGo = `#!/bin/sh
# f0615's stand-in go: logs each call, prints the canned stream for a -json run, and exits as told
printf '%s\n' "$*" >>"$F0615_GO_LOG"
case " $* " in
*" -json "*)
	cat "$F0615_GO_JSON"
	exit "${F0615_GO_EXIT:-0}"
	;;
esac
exit 0
`

const (
	streamPass = `{"Action":"start","Package":"budgetfix/fast"}
{"Action":"start","Package":"budgetfix/slow"}
# budgetfix/slow: a build line that is not JSON
{"Action":"pass","Package":"budgetfix/fast","Elapsed":0.1}
{"Action":"pass","Package":"budgetfix/slow","Elapsed":2.5}
`
	streamFail = `{"Action":"start","Package":"budgetfix/fast"}
{"Action":"start","Package":"budgetfix/bad"}
{"Action":"start","Package":"budgetfix/hung"}
{"Action":"output","Package":"budgetfix/hung","Output":"still going\n"}
{"Action":"pass","Package":"budgetfix/fast","Elapsed":0.1}
{"Action":"fail","Package":"budgetfix/bad","Elapsed":0.2}
`
)

type budgetRig struct {
	t        *testing.T
	bin, dir string
	log      string
}

func newBudgetRig(t *testing.T) *budgetRig {
	t.Helper()
	bin := build(t, goDir(t), "./cmd/gobudget")
	dir := t.TempDir()
	write(t, filepath.Join(dir, "bin", "go"), standInGo)
	if err := os.Chmod(filepath.Join(dir, "bin", "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &budgetRig{t: t, bin: bin, dir: dir, log: filepath.Join(dir, "go.log")}
}

// run runs gobudget with the canned stream and the stand-in's exit code, and returns its result and the stand-in's calls.
func (r *budgetRig) run(stream string, goExit string, args ...string) (result, []string) {
	r.t.Helper()
	os.Remove(r.log)
	js := filepath.Join(r.dir, "stream.json")
	write(r.t, js, stream)
	env := []string{
		"PATH=" + filepath.Join(r.dir, "bin") + string(os.PathListSeparator) + os.Getenv("PATH"),
		"F0615_GO_LOG=" + r.log, "F0615_GO_JSON=" + js, "F0615_GO_EXIT=" + goExit,
	}
	res := run(r.t, r.dir, env, r.bin, args...)
	b, _ := os.ReadFile(r.log)
	return res, lines(string(b))
}

func count(calls []string, needle string) int {
	n := 0
	for _, c := range calls {
		if strings.Contains(" "+c+" ", needle) {
			n++
		}
	}
	return n
}

func TestF0615AC6_WithinBudgetStopsAtTheFirstAttempt(t *testing.T) {
	r := newBudgetRig(t)
	res, calls := r.run(streamPass, "0", "--budget", "30s", "--attempts", "3", "--load-wait", "0s")
	if res.code != 0 {
		t.Fatalf("a passing run within budget must exit 0, got %d:\n%s", res.code, res.all())
	}
	if n := count(calls, " -json "); n != 1 {
		t.Errorf("it must stop at the first attempt within budget: %d attempts ran (%v)", n, calls)
	}
	if count(calls, " -run ") < 1 || !strings.Contains(strings.Join(calls, "\n"), "-count=1") {
		t.Errorf("it must warm the build with an untimed go test -run of no test, and run go test -count=1: %v", calls)
	}
	out := res.stdout
	if !strings.Contains(out, "gobudget: attempt 1:") || !strings.Contains(out, "within the 30s budget") || !strings.Contains(out, " CPUs") {
		t.Errorf("the attempt line must give the attempt, the CPU count and the verdict:\n%s", out)
	}
	slow := ""
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "gobudget: slowest by elapsed:") {
			slow = l
		}
	}
	if i, j := strings.Index(slow, "budgetfix/slow"), strings.Index(slow, "budgetfix/fast"); i < 0 || j < 0 || i > j {
		t.Errorf("the slowest-by-elapsed line must list budgetfix/slow before budgetfix/fast: %q", slow)
	}
}

func TestF0615AC6_OverBudgetRunsEveryAttempt(t *testing.T) {
	r := newBudgetRig(t)
	res, calls := r.run(streamPass, "0", "--budget", "1ns", "--attempts", "2", "--load-wait", "0s")
	if res.code != 1 || !strings.Contains(res.stdout, "over the 1ns budget") {
		t.Errorf("an over-budget run must exit 1 saying so, got %d:\n%s", res.code, res.all())
	}
	if n := count(calls, " -json "); n != 2 {
		t.Errorf("--attempts 2 over budget must run exactly 2 attempts, ran %d", n)
	}
}

func TestF0615AC6_FailingPackagesAreNamed(t *testing.T) {
	r := newBudgetRig(t)
	res, _ := r.run(streamFail, "1", "--budget", "30s", "--attempts", "1", "--load-wait", "0s")
	if res.code != 1 || !strings.Contains(res.stdout, ": FAILED") {
		t.Errorf("a failing run must exit 1 with a FAILED attempt line, got %d:\n%s", res.code, res.all())
	}
	for _, want := range []string{"FAIL budgetfix/bad", "FAIL budgetfix/hung"} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("the report must name %q (a fail action, and a package with no final action):\n%s", want, res.stdout)
		}
	}
	if strings.Contains(res.stdout, "FAIL budgetfix/fast") {
		t.Errorf("a passing package must never be named as failing:\n%s", res.stdout)
	}
}

func TestF0615AC6_TheLoadWaitFollowsItsFlags(t *testing.T) {
	r := newBudgetRig(t)
	start := time.Now()
	res, _ := r.run(streamPass, "0", "--budget", "30s", "--load-max", "0", "--load-wait", "300ms", "--load-poll", "20ms")
	took := time.Since(start)
	switch {
	case strings.Contains(res.all(), "running anyway"):
		if took < 300*time.Millisecond {
			t.Errorf("a load above --load-max must be waited on for --load-wait (300ms), but the run took %v", took)
		}
	case strings.Contains(res.all(), "load unknown"):
		t.Logf("the load is unreadable here: gobudget said so and did not wait")
	default:
		t.Errorf("with --load-max 0 the load can never fall below it: gobudget must wait and say it runs anyway:\n%s", res.all())
	}
	res, _ = r.run(streamPass, "0", "--budget", "30s", "--load-max", "0", "--load-wait", "0s")
	if strings.Contains(res.all(), "running anyway") {
		t.Errorf("--load-wait 0s must never wait:\n%s", res.all())
	}
	res, _ = r.run(streamPass, "0", "--budget", "30s", "--load-max", "1000000", "--load-wait", "300ms", "--load-poll", "20ms")
	if strings.Contains(res.all(), "running anyway") {
		t.Errorf("a load below --load-max must not be waited on:\n%s", res.all())
	}
}

func TestF0615AC6_CPUAndWrap(t *testing.T) {
	r := newBudgetRig(t)
	_, calls := r.run(streamPass, "0", "--budget", "30s", "--load-wait", "0s", "--cpu", "--", "./a", "./b")
	joined := strings.Join(calls, "\n")
	if count(calls, " -exec ") < 1 || !strings.Contains(joined, "--wrap") {
		t.Errorf("--cpu must run go test with -exec \"<gobudget> --wrap <log>\": %v", calls)
	}
	for _, c := range calls {
		if strings.Contains(c, " -json ") && !strings.HasSuffix(c, "./a ./b") {
			t.Errorf("the packages given after -- must be what go test runs: %q", c)
		}
	}
	logf := filepath.Join(t.TempDir(), "cpu.log")
	w := run(t, r.dir, nil, r.bin, "--wrap", logf, "/bin/sh", "-c", "exit 3")
	if w.code != 3 {
		t.Errorf("--wrap must exit with the wrapped binary's code (3), got %d:\n%s", w.code, w.all())
	}
	b, _ := os.ReadFile(logf)
	ls := lines(string(b))
	if len(ls) != 1 || len(strings.Split(ls[0], "\t")) != 3 {
		t.Errorf("--wrap must append one \"<dir>\\t<user>\\t<system>\" line, got %q", b)
	}
}

func TestF0615AC6_ABadFlagRunsNothing(t *testing.T) {
	r := newBudgetRig(t)
	res, calls := r.run(streamPass, "0", "--no-such-flag")
	if res.code != 2 || !strings.Contains(res.stderr, "gobudget") || len(calls) != 0 {
		t.Errorf("a bad flag must exit 2 with usage on stderr and start no go, got %d, calls %v:\n%s", res.code, calls, res.all())
	}
}
