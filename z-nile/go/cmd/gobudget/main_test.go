package main

import (
	"bytes"
	"strings"
	"testing"
)

// R25: --min-cpus above the machine's count says why, exits 3 and returns before anything starts; a bad value exits 2.
// serial: replaces the package's numCPU seam
func TestMinCPUs(t *testing.T) {
	old := numCPU
	numCPU = func() int { return 8 }
	defer func() { numCPU = old }()
	var out, errb bytes.Buffer
	if code := run([]string{"--min-cpus", "18", "--load-wait", "0s"}, &out, &errb); code != 3 {
		t.Fatalf("--min-cpus 18 on 8 CPUs exited %d (%s%s); want 3", code, out.String(), errb.String())
	}
	if got := out.String(); got != "gobudget: not judged: this machine has 8 CPUs, the budget is measured on 18\n" {
		t.Errorf("said %q", got)
	}
	for _, bad := range [][]string{{"--min-cpus", "x"}, {"--min-cpus", "-1"}} {
		out.Reset()
		errb.Reset()
		if code := run(bad, &out, &errb); code != 2 {
			t.Errorf("%v exited %d; a bad flag exits 2", bad, code)
		}
		if !strings.Contains(errb.String(), "usage: gobudget") || !strings.Contains(errb.String(), "--min-cpus") {
			t.Errorf("%v said %q", bad, errb.String())
		}
	}
}
