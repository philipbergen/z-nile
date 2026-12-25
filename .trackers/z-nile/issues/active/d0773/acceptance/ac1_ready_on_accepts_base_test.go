// d0773 AC1: ./zn ready <R-id|issue-id> --on <base-raft> accepts a check.sh (on origin/main)
// referencing a file introduced by the unlanded base raft's finished tip commit (and files on origin/main),
// even after origin/main moves past the base raft, while still reading check.sh from origin/main.
package d0773acc

import (
	"strings"
	"testing"
)

func TestD0773AC1_ReadyOnAcceptsBasePaths(t *testing.T) {
	r := newD773Repo(t)
	r.write(r.main, d773Rafts+"R0010/R0010.md", d773RaftDoc("R0010", "chore", "c0020"), 0o644)
	r.write(r.main, d773Rafts+"R0010/check.sh", d773Check("true"), 0o755)
	r.write(r.main, d773Items+"c0020/c0020.md", d773IssueDoc("c0020", "chore", "R0010", ""), 0o644)
	r.write(r.main, d773Items+"c0020/check.sh", d773Check("true"), 0o755)

	// R0020 (f0030) checks both the unlanded base file and a file added later on origin/main.
	r.write(r.main, d773Rafts+"R0020/R0020.md", d773RaftDoc("R0020", "feature", "f0030"), 0o644)
	r.write(r.main, d773Rafts+"R0020/check.sh", d773Check("true"), 0o755)
	r.write(r.main, d773Items+"f0030/f0030.md", d773IssueDoc("f0030", "feature", "R0020", "c0020"), 0o644)
	r.write(r.main, d773Items+"f0030/check.sh", d773Check("test -f "+d773BaseFile+" && test -f "+d773EarlyFile), 0o755)

	// f0031 is a single unrafted issue checking the unlanded base file via ready --on.
	r.write(r.main, d773Items+"f0031/f0031.md", d773IssueDoc("f0031", "feature", "", "c0020"), 0o644)
	r.write(r.main, d773Items+"f0031/check.sh", d773Check("test -f "+d773BaseFile), 0o755)
	r.commitPush("seed ac1")

	// Base raft introduces pickman/src/base.luau and tampers with f0030/check.sh on the base branch only.
	r.buildBaseRaft(map[string]string{
		d773Items + "f0030/check.sh": d773Check("test -f " + d773BaseBadFile),
	})

	// origin/main advances with pickman/src/early.luau (not in R0010's tree).
	r.pushElsewhere("pickman/"+d773EarlyFile, "return \"early\"\n", "elsewhere: early")
	r.mustGit(r.main, "fetch", "-q", "origin")

	out, errOut, code := r.runZN(r.main, nil, "ready", "R0020", "--on", "R0010")
	if code != 0 {
		t.Fatalf("ready R0020 --on R0010 failed (%d): stdout=%q stderr=%q", code, out, errOut)
	}
	if body := r.mustGit(r.origin, "log", "-1", "--format=%B", "--grep=^tracker: ready R0020 ", "main"); !strings.Contains(body, "On: R0010") {
		t.Fatalf("ready R0020 commit missing On: R0010:\n%s", body)
	}

	out, errOut, code = r.runZN(r.main, nil, "ready", "f0031", "--on", "R0010")
	if code != 0 {
		t.Fatalf("ready f0031 --on R0010 failed (%d): stdout=%q stderr=%q", code, out, errOut)
	}
	fields := strings.Fields(out)
	if len(fields) < 2 || fields[0] != "readied" || !strings.HasPrefix(fields[1], "R") || fields[1] == "R0020" {
		t.Fatalf("ready f0031 --on R0010 unexpected output: %q", out)
	}
	singleRaft := fields[1]
	if body := r.mustGit(r.origin, "log", "-1", "--format=%B", "--grep=^tracker: ready "+singleRaft+" ", "main"); !strings.Contains(body, "On: R0010") {
		t.Fatalf("ready f0031 (%s) commit missing On: R0010:\n%s", singleRaft, body)
	}
}
