// Package gobudget measures an uncached `go test` run against a wall-clock budget (f0615): it reads `go test -json`
// streams and the per-binary CPU log that `gobudget --wrap` writes, judges attempts against the budget, renders the
// report, and waits for the machine's load to fall before a run. It is the pure core of cmd/gobudget, the one definition
// of the measurement f0643 judges the module's budget by (90 s, the owner's ruling of 2026-12-18; f0670 carries the
// 12-second target).
package gobudget

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PackageTime is one package's final result in a `go test -json` stream.
type PackageTime struct {
	ImportPath string
	Elapsed    time.Duration
	Outcome    string        // "pass", "fail" or "skip"
	CPU        time.Duration // user+system of the package's test binary and its children; 0 unless measured with --cpu
}

// Attempt is one measured run.
type Attempt struct {
	Wall     time.Duration
	CPU      time.Duration // user+system of go test and everything it waited for
	Load     float64       // 1-minute load average just before the run; -1 when unreadable
	CPUs     int           // runtime.NumCPU()
	Packages []PackageTime
	Failed   bool // a package failed, or go test exited non-zero
}

// event is the part of one `go test -json` line gobudget reads.
type event struct {
	Action  string
	Package string
	Test    string
	Elapsed float64
}

// ParseTestJSON reads a `go test -json` stream and returns each package's final outcome and elapsed, slowest first.
// Lines that are not JSON are skipped; a package with no final action is reported as "fail".
func ParseTestJSON(r io.Reader) ([]PackageTime, error) {
	byPkg := map[string]*PackageTime{}
	var order []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var e event
		if json.Unmarshal([]byte(line), &e) != nil || e.Package == "" {
			continue
		}
		p, ok := byPkg[e.Package]
		if !ok {
			p = &PackageTime{ImportPath: e.Package}
			byPkg[e.Package] = p
			order = append(order, e.Package)
		}
		if e.Test != "" {
			continue // a test's own result is not the package's
		}
		switch e.Action {
		case "pass", "fail", "skip":
			p.Outcome = e.Action
			p.Elapsed = seconds(e.Elapsed)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	out := make([]PackageTime, 0, len(order))
	for _, name := range order {
		p := *byPkg[name]
		if p.Outcome == "" {
			p.Outcome = "fail"
		}
		out = append(out, p)
	}
	sortByElapsed(out)
	return out, nil
}

// ParseCPULog reads the --wrap log (one "<package dir>\t<user seconds>\t<system seconds>" line per test binary).
func ParseCPULog(r io.Reader) (map[string]time.Duration, error) {
	out := map[string]time.Duration{}
	sc := bufio.NewScanner(r)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			return nil, fmt.Errorf("gobudget: cpu log line %d: want 3 tab-separated fields, got %d", n, len(f))
		}
		user, err1 := strconv.ParseFloat(f[1], 64)
		sys, err2 := strconv.ParseFloat(f[2], 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("gobudget: cpu log line %d: the seconds do not parse: %q", n, line)
		}
		out[f[0]] += seconds(user) + seconds(sys)
	}
	return out, sc.Err()
}

// Judge returns the best attempt (the fastest that did not fail, else the last) and whether it is within budget.
func Judge(budget time.Duration, attempts []Attempt) (best Attempt, ok bool) {
	found := false
	for _, a := range attempts {
		if a.Failed {
			continue
		}
		if !found || a.Wall < best.Wall {
			best, found = a, true
		}
	}
	if !found {
		if len(attempts) == 0 {
			return Attempt{}, false
		}
		return attempts[len(attempts)-1], false
	}
	return best, best.Wall < budget
}

// budgetText is how the report names the budget: whole seconds as "<n>s" (90 s reads "90s", which f0643's check.sh looks
// for), any other in Go's form.
func budgetText(budget time.Duration) string {
	if budget > 0 && budget%time.Second == 0 {
		return strconv.FormatInt(int64(budget/time.Second), 10) + "s"
	}
	return budget.String()
}

// Report renders the attempts and the slowest `top` packages of the best attempt, by elapsed and (when measured) by CPU.
func Report(budget time.Duration, attempts []Attempt, top int) string {
	var b strings.Builder
	for i, a := range attempts {
		verdict := "within the " + budgetText(budget) + " budget"
		switch {
		case a.Failed:
			verdict = "FAILED"
		case a.Wall >= budget:
			verdict = "over the " + budgetText(budget) + " budget"
		}
		fmt.Fprintf(&b, "gobudget: attempt %d: %s wall, %.1f CPU-s, load %s, %d CPUs, %d packages: %s\n",
			i+1, a.Wall.Round(time.Millisecond), a.CPU.Seconds(), loadText(a.Load), a.CPUs, len(a.Packages), verdict)
		if a.Failed {
			for _, p := range a.Packages {
				if p.Outcome == "fail" {
					fmt.Fprintf(&b, "FAIL %s\n", p.ImportPath)
				}
			}
		}
	}
	if len(attempts) == 0 {
		return b.String()
	}
	best, _ := Judge(budget, attempts)
	pkgs := append([]PackageTime(nil), best.Packages...)
	sortByElapsed(pkgs)
	fmt.Fprintf(&b, "gobudget: slowest by elapsed: %s\n", list(pkgs, top, func(p PackageTime) time.Duration { return p.Elapsed }))
	measured := false
	for _, p := range pkgs {
		if p.CPU > 0 {
			measured = true
		}
	}
	if measured {
		sort.SliceStable(pkgs, func(i, j int) bool { return pkgs[i].CPU > pkgs[j].CPU })
		fmt.Fprintf(&b, "gobudget: slowest by CPU: %s\n", list(pkgs, top, func(p PackageTime) time.Duration { return p.CPU }))
	}
	return b.String()
}

// WaitLoad reads the load every poll until it is below max or wait has passed, and returns the last load read (-1 when
// it cannot be read) and the line to print, if any. read reports false when the load cannot be read; sleep and now are
// the clock (time.Sleep and time.Now outside tests). A zero wait never waits.
func WaitLoad(read func() (float64, bool), max float64, wait, poll time.Duration, sleep func(time.Duration), now func() time.Time) (float64, string) {
	l, ok := read()
	if !ok {
		return -1, "gobudget: load unknown"
	}
	if l < max {
		return l, ""
	}
	if wait <= 0 {
		return l, ""
	}
	if poll <= 0 {
		poll = time.Second
	}
	deadline := now().Add(wait)
	for now().Before(deadline) {
		step := poll
		if left := deadline.Sub(now()); left < step {
			step = left
		}
		sleep(step)
		if l, ok = read(); !ok {
			return -1, "gobudget: load unknown"
		}
		if l < max {
			return l, ""
		}
	}
	return l, fmt.Sprintf("gobudget: load %s still at or above %s after %s; running anyway", loadText(l), strconv.FormatFloat(max, 'f', -1, 64), wait)
}

// ParseLoad reads the 1-minute load from `sysctl -n vm.loadavg` ("{ 1.23 4.56 7.89 }") or /proc/loadavg ("1.23 4.56 ...").
func ParseLoad(text string) (float64, bool) {
	f := strings.Fields(strings.NewReplacer("{", " ", "}", " ").Replace(text))
	if len(f) == 0 {
		return 0, false
	}
	l, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return 0, false
	}
	return l, true
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

func loadText(l float64) string {
	if l < 0 {
		return "unknown"
	}
	return strconv.FormatFloat(l, 'f', 2, 64)
}

func sortByElapsed(p []PackageTime) {
	sort.SliceStable(p, func(i, j int) bool {
		if p[i].Elapsed != p[j].Elapsed {
			return p[i].Elapsed > p[j].Elapsed
		}
		return p[i].ImportPath < p[j].ImportPath
	})
}

func list(p []PackageTime, top int, by func(PackageTime) time.Duration) string {
	if top <= 0 || top > len(p) {
		top = len(p)
	}
	parts := make([]string, 0, top)
	for _, x := range p[:top] {
		parts = append(parts, by(x).Round(time.Millisecond).String()+" "+x.ImportPath)
	}
	if len(parts) == 0 {
		return "(none)"
	}
	return strings.Join(parts, "; ")
}
