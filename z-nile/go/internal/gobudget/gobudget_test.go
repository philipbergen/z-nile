package gobudget

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseTestJSONReadsFinalPackageResults(t *testing.T) {
	t.Parallel()
	stream := `{"Action":"start","Package":"m/fast"}
{"Action":"start","Package":"m/slow"}
# m/slow: a build line that is not JSON
not json at all
{"Action":"run","Package":"m/slow","Test":"TestX"}
{"Action":"fail","Package":"m/slow","Test":"TestX","Elapsed":9}
{"Action":"pass","Package":"m/fast","Elapsed":0.1}
{"Action":"fail","Package":"m/slow","Elapsed":2.5}
{"Action":"start","Package":"m/hung"}
{"Action":"output","Package":"m/hung","Output":"still going\n"}
{"Action":"skip","Package":"m/none","Elapsed":0}
`
	got, err := ParseTestJSON(strings.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}
	want := []PackageTime{
		{ImportPath: "m/slow", Elapsed: 2500 * time.Millisecond, Outcome: "fail"},
		{ImportPath: "m/fast", Elapsed: 100 * time.Millisecond, Outcome: "pass"},
		{ImportPath: "m/hung", Outcome: "fail"},
		{ImportPath: "m/none", Outcome: "skip"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("package %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestParseCPULogSumsEachFolder(t *testing.T) {
	t.Parallel()
	got, err := ParseCPULog(strings.NewReader("/m/a\t1.5\t0.5\n\n/m/b\t0.25\t0\n/m/a\t1\t1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got["/m/a"] != 4*time.Second || got["/m/b"] != 250*time.Millisecond || len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	if _, err := ParseCPULog(strings.NewReader("/m/a\t1\n")); err == nil {
		t.Fatal("a line with two fields must be an error")
	}
	if _, err := ParseCPULog(strings.NewReader("/m/a\tx\t1\n")); err == nil {
		t.Fatal("seconds that do not parse must be an error")
	}
}

func TestJudgeTakesTheFastestPassingAttempt(t *testing.T) {
	t.Parallel()
	a := []Attempt{{Wall: 20 * time.Second}, {Wall: 5 * time.Second, Failed: true}, {Wall: 11 * time.Second}, {Wall: 15 * time.Second}}
	best, ok := Judge(12*time.Second, a)
	if !ok || best.Wall != 11*time.Second {
		t.Fatalf("best %v ok %v, want the 11s attempt within budget", best.Wall, ok)
	}
	if best, ok := Judge(10*time.Second, a); ok || best.Wall != 11*time.Second {
		t.Fatalf("over budget: best %v ok %v", best.Wall, ok)
	}
	failed := []Attempt{{Wall: time.Second, Failed: true}, {Wall: 2 * time.Second, Failed: true}}
	if best, ok := Judge(time.Minute, failed); ok || best.Wall != 2*time.Second {
		t.Fatalf("every attempt failed: want the last, not ok; got %v %v", best.Wall, ok)
	}
	if _, ok := Judge(time.Minute, nil); ok {
		t.Fatal("no attempt is never within budget")
	}
	if _, ok := Judge(10*time.Second, []Attempt{{Wall: 10 * time.Second}}); ok {
		t.Fatal("an attempt equal to the budget is not under it")
	}
}

func TestReportNamesAttemptsFailuresAndTheSlowest(t *testing.T) {
	t.Parallel()
	pass := Attempt{Wall: 3 * time.Second, CPU: 40 * time.Second, Load: 2.5, CPUs: 18, Packages: []PackageTime{
		{ImportPath: "m/a", Elapsed: time.Second, Outcome: "pass", CPU: 9 * time.Second},
		{ImportPath: "m/b", Elapsed: 2 * time.Second, Outcome: "pass", CPU: time.Second},
	}}
	fail := Attempt{Wall: 4 * time.Second, Load: -1, CPUs: 18, Failed: true, Packages: []PackageTime{
		{ImportPath: "m/a", Outcome: "pass"}, {ImportPath: "m/bad", Outcome: "fail"},
	}}
	out := Report(12*time.Second, []Attempt{fail, pass}, 1)
	for _, want := range []string{
		"gobudget: attempt 1: 4s wall, 0.0 CPU-s, load unknown, 18 CPUs, 2 packages: FAILED\n",
		"FAIL m/bad\n",
		"gobudget: attempt 2: 3s wall, 40.0 CPU-s, load 2.50, 18 CPUs, 2 packages: within the 12s budget\n",
		"gobudget: slowest by elapsed: 2s m/b\n",
		"gobudget: slowest by CPU: 9s m/a\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the report lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "FAIL m/a") {
		t.Errorf("a passing package is never named as failing:\n%s", out)
	}
	over := Report(time.Second, []Attempt{pass}, 10)
	if !strings.Contains(over, ": over the 1s budget") || !strings.Contains(over, "2s m/b; 1s m/a") {
		t.Errorf("over budget, every package by elapsed:\n%s", over)
	}
	unmeasured := Report(time.Minute, []Attempt{fail}, 10)
	if strings.Contains(unmeasured, "slowest by CPU") {
		t.Errorf("without --cpu there is no CPU line:\n%s", unmeasured)
	}
	// A budget of whole seconds reads in seconds (f0643's 90 s, ruling B: check.sh looks for "within the 90s budget");
	// any other keeps Go's form.
	long := Attempt{Wall: 100 * time.Second, Load: 1, CPUs: 18}
	for _, c := range []struct {
		budget time.Duration
		a      Attempt
		want   string
	}{
		{90 * time.Second, pass, ": within the 90s budget\n"},
		{90 * time.Second, long, ": over the 90s budget\n"},
		{1500 * time.Millisecond, long, ": over the 1.5s budget\n"},
	} {
		if got := Report(c.budget, []Attempt{c.a}, 1); !strings.Contains(got, c.want) {
			t.Errorf("a %v budget does not say %q:\n%s", c.budget, c.want, got)
		}
	}
}

// fakeClock is a clock that moves only when slept on.
type fakeClock struct {
	at    time.Time
	slept time.Duration
}

func (c *fakeClock) now() time.Time { return c.at }
func (c *fakeClock) sleep(d time.Duration) {
	c.at = c.at.Add(d)
	c.slept += d
}

func TestWaitLoadFollowsItsFlags(t *testing.T) {
	t.Parallel()
	high := func() (float64, bool) { return 9, true }
	c := &fakeClock{at: time.Unix(0, 0)}
	l, msg := WaitLoad(high, 4, 3*time.Second, time.Second, c.sleep, c.now)
	if l != 9 || c.slept != 3*time.Second || msg != "gobudget: load 9.00 still at or above 4 after 3s; running anyway" {
		t.Fatalf("a load that stays high: load %v slept %v msg %q", l, c.slept, msg)
	}
	c = &fakeClock{at: time.Unix(0, 0)}
	if _, msg := WaitLoad(high, 4, 0, time.Second, c.sleep, c.now); msg != "" || c.slept != 0 {
		t.Fatalf("a zero wait never waits: slept %v msg %q", c.slept, msg)
	}
	c = &fakeClock{at: time.Unix(0, 0)}
	if l, msg := WaitLoad(func() (float64, bool) { return 1, true }, 4, time.Minute, time.Second, c.sleep, c.now); l != 1 || msg != "" || c.slept != 0 {
		t.Fatalf("a load below the limit is not waited on: slept %v msg %q", c.slept, msg)
	}
	c = &fakeClock{at: time.Unix(0, 0)}
	if l, msg := WaitLoad(func() (float64, bool) { return 0, false }, 4, time.Minute, time.Second, c.sleep, c.now); l != -1 || msg != "gobudget: load unknown" || c.slept != 0 {
		t.Fatalf("an unreadable load: load %v slept %v msg %q", l, c.slept, msg)
	}
	reads := 0
	falling := func() (float64, bool) {
		reads++
		if reads >= 3 {
			return 2, true
		}
		return 8, true
	}
	c = &fakeClock{at: time.Unix(0, 0)}
	if l, msg := WaitLoad(falling, 4, time.Minute, 500*time.Millisecond, c.sleep, c.now); l != 2 || msg != "" || c.slept != time.Second {
		t.Fatalf("a load that falls: load %v slept %v msg %q", l, c.slept, msg)
	}
}

func TestParseLoadReadsBothForms(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]float64{"{ 1.23 4.56 7.89 }\n": 1.23, "0.50 0.40 0.30 1/200 123\n": 0.5} {
		if got, ok := ParseLoad(in); !ok || got != want {
			t.Errorf("ParseLoad(%q) = %v %v, want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "{ }", "x 1 2"} {
		if _, ok := ParseLoad(in); ok {
			t.Errorf("ParseLoad(%q) must fail", in)
		}
	}
}

func TestWrapExitsWithTheProgramsCodeAndAppendsOneLine(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "cpu.log")
	var out strings.Builder
	code, err := Wrap(log, []string{"/bin/sh", "-c", "echo hi; exit 3"}, nil, &out, &out)
	if err != nil || code != 3 || out.String() != "hi\n" {
		t.Fatalf("code %d err %v out %q", code, err, out.String())
	}
	if code, err := Wrap(log, []string{"/bin/sh", "-c", "exit 0"}, nil, &out, &out); err != nil || code != 0 {
		t.Fatalf("code %d err %v", code, err)
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("two runs append two lines, got %q", b)
	}
	if _, err := ParseCPULog(strings.NewReader(string(b))); err != nil {
		t.Fatalf("the log must parse: %v", err)
	}
	if _, err := Wrap(log, []string{filepath.Join(t.TempDir(), "no-such-program")}, nil, &out, &out); err == nil {
		t.Fatal("a program that cannot start is an error")
	}
	if code, err := Wrap("", []string{"/bin/true"}, nil, &out, &out); err == nil || code != 2 {
		t.Fatalf("no log: code %d err %v", code, err)
	}
}

func TestImportPathOfReadsTheModule(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "m", "internal", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "m", "go.mod"), []byte("module example.com/m\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ImportPathOf(filepath.Join(root, "m", "internal", "x")); got != "example.com/m/internal/x" {
		t.Errorf("got %q", got)
	}
	if got := ImportPathOf(filepath.Join(root, "m")); got != "example.com/m" {
		t.Errorf("got %q", got)
	}
	if got := ImportPathOf(root); got != "" {
		t.Errorf("no go.mod above: got %q", got)
	}
}
