// d0587 AC2: ./zn ready refuses a check.sh with a missing or non-home-relative path (single-issue and raft paths)
// naming the bad path without advancing origin/main, and readies valid items.
package d0587acc

import (
	"strings"
	"testing"
)

func TestD0587AC2_Ready(t *testing.T) {
	r := newD587Repo(t)
	badCmd := "test -f " + d587BadPath
	goodCmd := "test -f " + d587GoodSpec

	// c0010: single issue with missing path -> refused, origin/main unchanged.
	r.write(r.main, d587Items+"c0010/c0010.md", d587Doc("c0010", "", "prepared-amber-copper-falcon", ""), 0o644)
	r.write(r.main, d587Items+"c0010/check.sh", d587Check(badCmd), 0o755)
	// c0011: raft member with bad path.
	r.write(r.main, d587Items+"c0011/c0011.md", d587Doc("c0011", "R0010", "prepared-brisk-falcon-sunny", ""), 0o644)
	r.write(r.main, d587Items+"c0011/check.sh", d587Check(badCmd), 0o755)
	r.write(r.main, d587Rafts+"R0010/R0010.md", d587RaftDoc("R0010", "prepared-brisk-falcon-sunny", "c0011"), 0o644)
	r.write(r.main, d587Rafts+"R0010/check.sh", d587RaftCheck("true"), 0o755)
	// c0012: raft whose own check.sh has a bad path.
	r.write(r.main, d587Items+"c0012/c0012.md", d587Doc("c0012", "R0011", "prepared-clear-heron-jolly", ""), 0o644)
	r.write(r.main, d587Items+"c0012/check.sh", d587Check(goodCmd), 0o755)
	r.write(r.main, d587Rafts+"R0011/R0011.md", d587RaftDoc("R0011", "prepared-clear-heron-jolly", "c0012"), 0o644)
	r.write(r.main, d587Rafts+"R0011/check.sh", d587RaftCheck(badCmd), 0o755)
	// c0013: valid single issue -> readied.
	r.write(r.main, d587Items+"c0013/c0013.md", d587Doc("c0013", "", "prepared-dusky-otter-mellow", ""), 0o644)
	r.write(r.main, d587Items+"c0013/check.sh", d587Check(goodCmd), 0o755)
	// R0012: valid raft -> readied.
	r.write(r.main, d587Items+"c0014/c0014.md", d587Doc("c0014", "R0012", "prepared-quiet-silver-walrus", ""), 0o644)
	r.write(r.main, d587Items+"c0014/check.sh", d587Check(goodCmd), 0o755)
	r.write(r.main, d587Rafts+"R0012/R0012.md", d587RaftDoc("R0012", "prepared-quiet-silver-walrus", "c0014"), 0o644)
	r.write(r.main, d587Rafts+"R0012/check.sh", d587RaftCheck("true"), 0o755)
	base := r.commitPush("seed ready cases")

	for _, id := range []string{"c0010", "R0010", "R0011"} {
		out, errOut, code := r.runZN(r.main, nil, "ready", id)
		if code == 0 || !strings.Contains(out+errOut, d587BadPath) {
			t.Fatalf("ready %s: want non-zero naming %q, got code=%d out=%q err=%q", id, d587BadPath, code, out, errOut)
		}
		if head := r.mustGit(r.origin, "rev-parse", "main"); head != base {
			t.Fatalf("ready %s moved origin/main from %s to %s on refusal", id, base, head)
		}
	}

	if out, errOut, code := r.runZN(r.main, nil, "ready", "c0013"); code != 0 {
		t.Fatalf("ready c0013 (valid single): want 0, got code=%d out=%q err=%q", code, out, errOut)
	}
	if out, errOut, code := r.runZN(r.main, nil, "ready", "R0012"); code != 0 {
		t.Fatalf("ready R0012 (valid raft): want 0, got code=%d out=%q err=%q", code, out, errOut)
	}
}
