package f0643

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// TestF0643AC4_TheNetJudgesTheBudget runs inject_watchcmd_budget.go.txt inside internal/cmd/watchcmd of a copy of the
// module (design section 7, R26).
func TestF0643AC4_TheNetJudgesTheBudget(t *testing.T) {
	module := copyModule(t)
	inject(t, module, "inject_watchcmd_budget.go.txt", "internal/cmd/watchcmd/zz_f0643_budget_test.go")
	runInjected(t, module, "inject_watchcmd_budget.go.txt", "./internal/cmd/watchcmd")
}

// TestF0643AC4_GobudgetMinCPUs builds cmd/gobudget from a copy of the module and runs it with a stand-in go first on
// PATH: above the machine's CPU count it says why, exits 3 and starts no go; at or below it, it goes on and runs go
// (R25).
func TestF0643AC4_GobudgetMinCPUs(t *testing.T) {
	module := copyModule(t)
	bin := filepath.Join(t.TempDir(), "gobudget")
	if r := run(t, module, nil, "go", "build", "-buildvcs=false", "-o", bin, "./cmd/gobudget"); r.code != 0 {
		t.Fatalf("go build ./cmd/gobudget failed:\n%s", r.all())
	}
	stubs := t.TempDir()
	marker := filepath.Join(t.TempDir(), "go-ran")
	stub := "#!/bin/sh\necho \"$*\" >>'" + marker + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(stubs, "go"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	path := "PATH=" + stubs + string(os.PathListSeparator) + "/usr/bin:/bin"
	many := runtime.NumCPU() + 1000
	r := run(t, module, []string{path}, bin, "--min-cpus", strconv.Itoa(many), "--load-wait", "0s")
	want := "gobudget: not judged: this machine has " + strconv.Itoa(runtime.NumCPU()) + " CPUs, the budget is measured on " + strconv.Itoa(many)
	if r.code != 3 || !strings.Contains(r.all(), want) {
		t.Errorf("gobudget --min-cpus %d exited %d and said:\n%s\nwant exit 3 and %q", many, r.code, r.all(), want)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("gobudget started go on a machine it does not judge")
	}
	r = run(t, module, []string{path}, bin, "--min-cpus", "1", "--load-wait", "0s", "--attempts", "1")
	if r.code == 3 || strings.Contains(r.all(), "not judged") {
		t.Errorf("gobudget --min-cpus 1 did not judge this machine (exit %d):\n%s", r.code, r.all())
	}
	if _, err := os.Stat(marker); err != nil {
		t.Error("gobudget --min-cpus 1 started no go")
	}
	r = run(t, module, []string{path}, bin, "--min-cpus", "x")
	if r.code != 2 {
		t.Errorf("gobudget --min-cpus x exited %d; a bad flag exits 2", r.code)
	}
}
