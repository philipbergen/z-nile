// d0587 AC1: ./zn check-design refuses a check.sh with a missing or non-home-relative path (issue, staged issue, and raft)
// naming the bad path, and passes when valid.
package d0587acc

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestD0587AC1_CheckDesign(t *testing.T) {
	r := newD587Repo(t)
	badCmd := "test -f " + d587BadPath
	goodCmd := "test -f " + d587GoodSpec

	// c0010: missing path not in Touched modules -> refused.
	r.write(r.main, d587Items+"c0010/c0010.md", d587Doc("c0010", "", "prepared-amber-copper-falcon", ""), 0o644)
	r.write(r.main, d587Items+"c0010/check.sh", d587Check(badCmd), 0o755)
	// c0011: non-home-relative path (z-nile/ prefix from z-nile home) -> refused.
	nonHome := "z-nile/" + d587GoodSpec
	r.write(r.main, d587Items+"c0011/c0011.md", d587Doc("c0011", "", "prepared-brisk-falcon-sunny", ""), 0o644)
	r.write(r.main, d587Items+"c0011/check.sh", d587Check("test -f "+nonHome), 0o755)
	// c0012: valid existing path -> passes (also used for staged override below).
	r.write(r.main, d587Items+"c0012/c0012.md", d587Doc("c0012", "", "new-clear-heron-jolly", ""), 0o644)
	r.write(r.main, d587Items+"c0012/check.sh", d587Check(goodCmd), 0o755)
	// c0013: missing path explicitly listed in Touched modules -> passes.
	r.write(r.main, d587Items+"c0013/c0013.md", d587Doc("c0013", "", "prepared-dusky-otter-mellow", "z-nile/"+d587BadPath), 0o644)
	r.write(r.main, d587Items+"c0013/check.sh", d587Check(badCmd), 0o755)
	// R0010: raft whose member c0014 has a bad path -> refused.
	r.write(r.main, d587Items+"c0014/c0014.md", d587Doc("c0014", "R0010", "prepared-quiet-silver-walrus", ""), 0o644)
	r.write(r.main, d587Items+"c0014/check.sh", d587Check(badCmd), 0o755)
	r.write(r.main, d587Rafts+"R0010/R0010.md", d587RaftDoc("R0010", "prepared-quiet-silver-walrus", "c0014"), 0o644)
	r.write(r.main, d587Rafts+"R0010/check.sh", d587RaftCheck("true"), 0o755)
	r.commitPush("seed check-design cases")

	if out, errOut, code := r.runZN(r.main, nil, "check-design", "c0010"); code == 0 || !strings.Contains(out+errOut, d587BadPath) {
		t.Fatalf("check-design c0010: want non-zero naming %q, got code=%d out=%q err=%q", d587BadPath, code, out, errOut)
	}
	if out, errOut, code := r.runZN(r.main, nil, "check-design", "c0011"); code == 0 || !strings.Contains(out+errOut, nonHome) {
		t.Fatalf("check-design c0011: want non-zero naming %q, got code=%d out=%q err=%q", nonHome, code, out, errOut)
	}
	if out, errOut, code := r.runZN(r.main, nil, "check-design", "c0012"); code != 0 {
		t.Fatalf("check-design c0012: want 0, got code=%d out=%q err=%q", code, out, errOut)
	}
	if out, errOut, code := r.runZN(r.main, nil, "check-design", "c0013"); code != 0 {
		t.Fatalf("check-design c0013: want 0, got code=%d out=%q err=%q", code, out, errOut)
	}
	if out, errOut, code := r.runZN(r.main, nil, "check-design", "R0010"); code == 0 || !strings.Contains(out+errOut, d587BadPath) {
		t.Fatalf("check-design R0010: want non-zero naming %q, got code=%d out=%q err=%q", d587BadPath, code, out, errOut)
	}

	// Staged issue override: valid on main (c0012), bad path in real stage opened via `zn stage` -> refused.
	if out, errOut, code := r.runZN(r.main, nil, "status", "c0012", "preparing"); code != 0 {
		t.Fatalf("status c0012 preparing failed: code=%d out=%q err=%q", code, out, errOut)
	}
	if out, errOut, code := r.runZN(r.main, nil, "stage", "c0012"); code != 0 {
		t.Fatalf("stage c0012 failed: code=%d out=%q err=%q", code, out, errOut)
	}
	stage := filepath.Join(r.main, ".cache", "plumbing", "c0012")
	r.write(stage, d587Items+"c0012/check.sh", d587Check(badCmd), 0o755)
	if out, errOut, code := r.runZN(r.main, nil, "check-design", "c0012"); code == 0 || !strings.Contains(out+errOut, d587BadPath) {
		t.Fatalf("staged check-design c0012: want non-zero naming %q, got code=%d out=%q err=%q", d587BadPath, code, out, errOut)
	}
}
