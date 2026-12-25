// d0773 AC2: ./zn ready <R-id> --on <base-raft> still refuses paths missing from both origin/main and
// the base raft's tip (reading check.sh strictly from origin/main), and plain ./zn ready <R-id> refuses
// paths present only on an unlanded base raft, without advancing origin/main.
package d0773acc

import (
	"strings"
	"testing"
)

func TestD0773AC2_ReadyRefusesMissingPaths(t *testing.T) {
	r := newD773Repo(t)
	r.write(r.main, d773Rafts+"R0010/R0010.md", d773RaftDoc("R0010", "chore", "c0020"), 0o644)
	r.write(r.main, d773Rafts+"R0010/check.sh", d773Check("true"), 0o755)
	r.write(r.main, d773Items+"c0020/c0020.md", d773IssueDoc("c0020", "chore", "R0010", ""), 0o644)
	r.write(r.main, d773Items+"c0020/check.sh", d773Check("true"), 0o755)

	// R0021 references a path missing from both origin/main and R0010's tip.
	r.write(r.main, d773Rafts+"R0021/R0021.md", d773RaftDoc("R0021", "feature", "f0032"), 0o644)
	r.write(r.main, d773Rafts+"R0021/check.sh", d773Check("true"), 0o755)
	r.write(r.main, d773Items+"f0032/f0032.md", d773IssueDoc("f0032", "feature", "R0021", "c0020"), 0o644)
	r.write(r.main, d773Items+"f0032/check.sh", d773Check("test -f "+d773MissingFile), 0o755)

	// R0022 is a plain ready (no --on) referencing a file present only on unlanded R0010.
	r.write(r.main, d773Rafts+"R0022/R0022.md", d773RaftDoc("R0022", "feature", "f0033"), 0o644)
	r.write(r.main, d773Rafts+"R0022/check.sh", d773Check("true"), 0o755)
	r.write(r.main, d773Items+"f0033/f0033.md", d773IssueDoc("f0033", "feature", "R0022", ""), 0o644)
	r.write(r.main, d773Items+"f0033/check.sh", d773Check("test -f "+d773BaseFile), 0o755)
	r.commitPush("seed ac2")

	// Even if R0010 carries a clean check.sh override for f0032, ready must read check.sh from origin/main.
	r.buildBaseRaft(map[string]string{
		d773Items + "f0032/check.sh": d773Check("true"),
	})
	base := r.mustGit(r.origin, "rev-parse", "main")

	out, errOut, code := r.runZN(r.main, nil, "ready", "R0021", "--on", "R0010")
	if code == 0 || !strings.Contains(out+errOut, d773MissingFile) {
		t.Fatalf("ready R0021 --on R0010: want non-zero naming %q, got code=%d out=%q err=%q", d773MissingFile, code, out, errOut)
	}
	if head := r.mustGit(r.origin, "rev-parse", "main"); head != base {
		t.Fatalf("ready R0021 --on R0010 moved origin/main from %s to %s", base, head)
	}

	out, errOut, code = r.runZN(r.main, nil, "ready", "R0022")
	if code == 0 || !strings.Contains(out+errOut, d773BaseFile) {
		t.Fatalf("ready R0022 (plain): want non-zero naming %q, got code=%d out=%q err=%q", d773BaseFile, code, out, errOut)
	}
	if head := r.mustGit(r.origin, "rev-parse", "main"); head != base {
		t.Fatalf("ready R0022 (plain) moved origin/main from %s to %s", base, head)
	}
}
