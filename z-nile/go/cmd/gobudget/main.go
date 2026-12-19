// Command gobudget measures an uncached `go test` run of the current folder's module against a wall-clock budget (f0615):
// it warms the build untimed, waits for the machine's load to fall, then runs `go test -count=1 -json` up to --attempts
// times, stopping at the first attempt within budget, and prints the attempts and the slowest packages. With --cpu it
// also measures each test binary's CPU through `go test -exec "<gobudget> --wrap <log>"`. It exits 0 within budget, 1
// over budget or on a failing package, 2 on a bad flag, and 3 when --min-cpus says this machine is not one the budget is
// measured on (nothing is started then: f0643). The caller provides the signal jail:
// `pickman_signal_jail -- go run ./cmd/gobudget` from z-nile/go.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"znile/internal/gobudget"
)

const usage = `usage: gobudget [--budget 90s] [--attempts 3] [--load-wait 120s] [--load-max <NumCPU/2>] [--load-poll 1s] [--top 10] [--cpu] [--min-cpus 0] [--] [package ...]
       gobudget --wrap <log> <binary> [args...]`

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--wrap" {
		if len(os.Args) < 4 {
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
		code, err := gobudget.Wrap(os.Args[2], os.Args[3:], os.Stdin, os.Stdout, os.Stderr)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// numCPU is the machine's CPU count (a seam for the tests).
var numCPU = runtime.NumCPU

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gobudget", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	budget := fs.Duration("budget", 90*time.Second, "the wall-clock budget")
	attempts := fs.Int("attempts", 3, "the most attempts")
	loadWait := fs.Duration("load-wait", 120*time.Second, "how long to wait for the load to fall")
	loadMax := fs.Float64("load-max", float64(runtime.NumCPU())/2, "the 1-minute load to wait below")
	loadPoll := fs.Duration("load-poll", time.Second, "how often to read the load")
	top := fs.Int("top", 10, "how many slow packages to list")
	cpu := fs.Bool("cpu", false, "measure each test binary's CPU")
	minCPUs := fs.Int("min-cpus", 0, "judge only a machine with at least this many CPUs (0: any)")
	if err := fs.Parse(args); err != nil || *attempts < 1 || *budget <= 0 || *loadPoll <= 0 || *loadWait < 0 || *minCPUs < 0 {
		if err == nil {
			err = errors.New("--attempts must be at least 1, --budget and --load-poll positive, and --min-cpus not negative")
		}
		fmt.Fprintf(stderr, "gobudget: %v\n%s\n", err, usage)
		return 2
	}
	// 0. a machine the budget is not measured on is not judged, and nothing starts (f0643 R25)
	if n := numCPU(); n < *minCPUs {
		fmt.Fprintf(stdout, "gobudget: not judged: this machine has %d CPUs, the budget is measured on %d\n", n, *minCPUs)
		return 3
	}
	pkgs := fs.Args()
	if len(pkgs) == 0 {
		pkgs = []string{"./..."}
	}

	// 1. warm the build, untimed: compiling is not testing
	warm := exec.Command("go", append([]string{"test", "-count=1", "-run", "^$"}, pkgs...)...)
	warm.Stdout, warm.Stderr = io.Discard, stderr
	_ = warm.Run() // a build failure shows again, as a failed attempt

	// 2. wait for a quiet machine
	load, msg := gobudget.WaitLoad(readLoad, *loadMax, *loadWait, *loadPoll, time.Sleep, time.Now)
	if msg != "" {
		fmt.Fprintln(stdout, msg)
	}

	self, err := os.Executable()
	if err != nil {
		fmt.Fprintf(stderr, "gobudget: %v\n", err)
		return 1
	}
	// 3. the attempts
	var done []gobudget.Attempt
	for i := 0; i < *attempts; i++ {
		if i > 0 {
			if l, ok := readLoad(); ok {
				load = l
			} else {
				load = -1
			}
		}
		a, err := attempt(self, pkgs, *cpu, stderr)
		if err != nil {
			fmt.Fprintf(stderr, "gobudget: %v\n", err)
			return 1
		}
		a.Load = load
		done = append(done, a)
		if _, ok := gobudget.Judge(*budget, []gobudget.Attempt{a}); ok {
			break
		}
	}
	// 4. the report
	fmt.Fprint(stdout, gobudget.Report(*budget, done, *top))
	if _, ok := gobudget.Judge(*budget, done); ok {
		return 0
	}
	return 1
}

// attempt runs one timed `go test -count=1 -json` and measures it.
func attempt(self string, pkgs []string, cpu bool, stderr io.Writer) (gobudget.Attempt, error) {
	args := []string{"test", "-count=1", "-json"}
	var cpuLog string
	if cpu {
		f, err := os.CreateTemp("", "gobudget-cpu-*.log")
		if err != nil {
			return gobudget.Attempt{}, err
		}
		cpuLog = f.Name()
		f.Close()
		defer os.Remove(cpuLog)
		args = append(args, "-exec", self+" --wrap "+cpuLog)
	}
	args = append(args, pkgs...)
	cmd := exec.Command("go", args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, stderr
	start := time.Now()
	runErr := cmd.Run()
	wall := time.Since(start)
	var exit *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exit) {
		return gobudget.Attempt{}, fmt.Errorf("go test could not start: %v", runErr)
	}
	pkgTimes, err := gobudget.ParseTestJSON(&out)
	if err != nil {
		return gobudget.Attempt{}, err
	}
	a := gobudget.Attempt{Wall: wall, CPUs: runtime.NumCPU(), Packages: pkgTimes, Failed: runErr != nil}
	if cmd.ProcessState != nil {
		a.CPU = cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	}
	for _, p := range pkgTimes {
		if p.Outcome == "fail" {
			a.Failed = true
		}
	}
	if cpu {
		if f, err := os.Open(cpuLog); err == nil {
			byDir, perr := gobudget.ParseCPULog(f)
			f.Close()
			if perr != nil {
				return gobudget.Attempt{}, perr
			}
			byPkg := map[string]time.Duration{}
			for dir, d := range byDir {
				byPkg[gobudget.ImportPathOf(dir)] += d
			}
			for i := range a.Packages {
				a.Packages[i].CPU = byPkg[a.Packages[i].ImportPath]
			}
		}
	}
	return a, nil
}

// readLoad reads the 1-minute load average: sysctl on darwin, /proc/loadavg on Linux.
func readLoad() (float64, bool) {
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
		if err != nil {
			return 0, false
		}
		return gobudget.ParseLoad(string(out))
	}
	b, err := os.ReadFile(filepath.Join("/proc", "loadavg"))
	if err != nil {
		return 0, false
	}
	return gobudget.ParseLoad(strings.TrimSpace(string(b)))
}
