package f0450_acceptance_test

import (
	"strings"
	"testing"
)

func TestF0450AC1_ReadyClosesOnOriginMain(t *testing.T) {
	t.Parallel()

	// Case 1: off-main commit in Closes: must be refused by ready.
	fOff := newFixture(t)
	fOff.mustGit(fOff.root, "checkout", "-b", "side")
	fOff.write("z-nile/go/pkg/side.go", "package pkg\nfunc Side() int { return 2 }\n")
	offSHA := fOff.commitAll("f0010: side work")
	fOff.mustGit(fOff.root, "checkout", "main")
	fOff.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Work", "R0010", "normal", "auto", "- Delivers work.", ""))
	fOff.writeExec(".trackers/z-nile/issues/f0010/check.sh", simpleACSh)
	fOff.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "feature", "Close f0010", "f0010", "prepared-one-two-three", offSHA[:12], ""))
	fOff.writeExec(".trackers/z-nile/rafts/R0010/check.sh", raftChkTmpl)
	fOff.commitAll("seed R0010 with off-main Closes")
	fOff.pushMain()
	if _, errOut, code := fOff.runZn(nil, "ready", "R0010"); code == 0 || !strings.Contains(errOut, offSHA[:12]) {
		t.Fatalf("expected ready to refuse off-main Closes commit %s, got code=%d stderr=%q", offSHA[:12], code, errOut)
	}

	// Case 2: malformed / empty / duplicate / unresolvable Closes: lines must be refused by ready.
	for name, line := range map[string]string{
		"empty":        "Closes: \n",
		"non-hex":      "Closes: notasha\n",
		"duplicate":    "Closes: deadbeef\nCloses: cafebabe\n",
		"unresolvable": "Closes: deadbeef1234\n",
	} {
		fm := newFixture(t)
		fm.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Work", "R0010", "normal", "auto", "- Delivers work.", ""))
		fm.writeExec(".trackers/z-nile/issues/f0010/check.sh", simpleACSh)
		fm.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "feature", "Close f0010", "f0010", "prepared-one-two-three", "", line))
		fm.writeExec(".trackers/z-nile/rafts/R0010/check.sh", raftChkTmpl)
		fm.commitAll("seed malformed Closes " + name)
		fm.pushMain()
		if _, errOut, code := fm.runZn(nil, "ready", "R0010"); code == 0 || !strings.Contains(strings.ToLower(errOut), "closes") {
			t.Fatalf("%s: expected ready to refuse malformed Closes line, got code=%d stderr=%q", name, code, errOut)
		}
	}

	// Case 3: valid Closes: commit reachable from origin/main must be accepted by ready.
	fOK := newFixture(t)
	fOK.write("z-nile/go/pkg/sample.go", "package pkg\n\nfunc Value() int {\n\treturn 42\n}\n")
	onMainSHA := fOK.commitAll("f0010: merged implementation")
	fOK.pushMain()
	fOK.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Work", "R0010", "normal", "auto", "- Delivers work.", ""))
	fOK.writeExec(".trackers/z-nile/issues/f0010/check.sh", simpleACSh)
	fOK.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "feature", "Close f0010", "f0010", "prepared-one-two-three", onMainSHA[:12], ""))
	fOK.writeExec(".trackers/z-nile/rafts/R0010/check.sh", raftChkTmpl)
	fOK.commitAll("seed valid closing R0010")
	fOK.pushMain()
	if out, errOut, code := fOK.runZn(nil, "ready", "R0010"); code != 0 {
		t.Fatalf("expected ready to accept valid closing raft, got code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}
